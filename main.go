package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	httptransport "github.com/go-openapi/runtime/client"
	"github.com/go-openapi/strfmt"
	alertmanager "github.com/prometheus/alertmanager/api/v2/client"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
	"github.com/prometheus/alertmanager/api/v2/models"
)

type AccountDescriber interface {
	ListAccountAliases(context.Context, *iam.ListAccountAliasesInput, ...func(*iam.Options)) (*iam.ListAccountAliasesOutput, error)
}

type AlarmDescriber interface {
	DescribeAlarms(context.Context, *cloudwatch.DescribeAlarmsInput, ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error)
	ListTagsForResource(context.Context, *cloudwatch.ListTagsForResourceInput, ...func(*cloudwatch.Options)) (*cloudwatch.ListTagsForResourceOutput, error)
}

type AlertSender interface {
	PostAlerts(*alert.PostAlertsParams, ...alert.ClientOption) (*alert.PostAlertsOK, error)
}

type Clock func() time.Time

type Alarm struct {
	Actions               []string
	ARN                   string
	AWSAccountID          string
	AWSRegion             string
	Description           string
	DiscoveryMethod       string
	Name                  string
	StateValue            cloudwatchtypes.StateValue
	NewStateReason        string
	OldStateValue         cloudwatchtypes.StateValue
	StateUpdatedTimestamp *time.Time
	// TODO: Trigger
	/*
		"TreatMissingData": "- TreatMissingData:                    missing",
		"EvaluateLowSampleCountPercentile": ""
	*/
	TriggerComparisonOperator string
	TriggerDimensions         map[string]string
	TriggerEvaluationPeriods  int64
	TriggerMetric             string
	TriggerNamespace          string
	TriggerPeriod             int64
	TriggerStatistic          string
	TriggerThreshold          float64
	Unit                      cloudwatchtypes.StandardUnit
}

func AlarmToPostableAlert(alarm *Alarm, alarmDescriber AlarmDescriber, account AccountDescriber, clock Clock) (*models.PostableAlert, error) {
	for _, action := range alarm.Actions {
		if strings.HasPrefix(action, "arn:aws:autoscaling:") {
			return nil, nil
		}
	}

	listTagsOutput, listTagsErr := alarmDescriber.ListTagsForResource(context.Background(), &cloudwatch.ListTagsForResourceInput{
		ResourceARN: &alarm.ARN,
	})
	if listTagsErr != nil {
		return nil, listTagsErr
	}

	annotations := models.LabelSet{
		"cw_alarm_actions":        strings.Join(alarm.Actions, ","),
		"cw_alarm_previous_state": string(alarm.OldStateValue),
		"cw_alarm_state":          string(alarm.StateValue),
		"cw_comparisonoperator":   alarm.TriggerComparisonOperator,
		"cw_discoverymethod":      alarm.DiscoveryMethod,
		"cw_evaluationperiods":    fmt.Sprintf("%d", alarm.TriggerEvaluationPeriods),
		"cw_metric_unit":          string(alarm.Unit),
		"cw_period":               fmt.Sprintf("%d", alarm.TriggerPeriod),
		"cw_statistic":            alarm.TriggerStatistic,
		"cw_threshold":            fmt.Sprintf("%f", alarm.TriggerThreshold),
		"cw_transition_reason":    alarm.NewStateReason,
		"description":             alarm.Description,
	}

	labels := models.LabelSet{
		"alertname":    "cloudwatch-" + alarm.Name,
		"AlarmARN":     alarm.ARN,
		"cw_metric":    alarm.TriggerMetric,
		"cw_namespace": alarm.TriggerNamespace,
		"source":       "cloudwatch-alarms",
	}

	if _, present := os.LookupEnv("LABEL_aws_account"); !present {
		listAccountAliasesOutput, listAccountAliasesErr := account.ListAccountAliases(context.Background(), &iam.ListAccountAliasesInput{})
		if listAccountAliasesErr != nil {
			fmt.Printf("Failed to list account aliases: %v\n", listAccountAliasesErr)
		} else {
			labels["aws_account"] = listAccountAliasesOutput.AccountAliases[0]
		}
	}

	env_vars := os.Environ()
	for _, env := range env_vars {
		if strings.HasPrefix(env, "LABEL_") {
			env_parts := strings.SplitN(env, "=", 2)
			label, _ := strings.CutPrefix("LABEL_", env_parts[0])
			labels[label] = env_parts[1]
		}
	}

	if alarm.AWSAccountID != "" {
		labels["aws_account_id"] = alarm.AWSAccountID
	} else {
		labels["aws_account_id"] = strings.Split(alarm.ARN, ":")[4]
	}

	if alarm.AWSRegion != "" {
		labels["aws_region"] = alarm.AWSRegion
	} else {
		labels["aws_region"] = strings.Split(alarm.ARN, ":")[3]
	}

	for _, tag := range listTagsOutput.Tags {
		labels["tag_"+*tag.Key] = *tag.Value
	}

	if required_tag, present := os.LookupEnv("REQUIRED_TAG"); !present {
		if _, exists := labels["tag_"+required_tag]; !exists {
			return nil, nil
		}
	}

	for dimension, value := range alarm.TriggerDimensions {
		labels["cw_dim_"+dimension] = value
	}

	alert := models.PostableAlert{
		Annotations: annotations,
		Alert: models.Alert{
			Labels: labels,
		},
	}

	switch stateValue := alarm.StateValue; stateValue {
	case cloudwatchtypes.StateValueAlarm:
		alert.StartsAt = strfmt.DateTime(*alarm.StateUpdatedTimestamp)
		alert.EndsAt = strfmt.DateTime(clock().Add(time.Minute * 5))
	case cloudwatchtypes.StateValueOk:
		alert.EndsAt = strfmt.DateTime(*alarm.StateUpdatedTimestamp)
	}

	return &alert, nil
}

func AlertmanagerClient() (*alertmanager.AlertmanagerAPI, error) {
	var alertManagerHost = os.Getenv("ALERTMANAGER_HOST")
	var alertManagerBasePath = os.Getenv("ALERTMANAGER_BASE_PATH")

	if alertManagerHost == "" {
		return nil, fmt.Errorf("ALERTMANAGER_HOST environment variable is required and unset")
	}
	if alertManagerBasePath == "" {
		return nil, fmt.Errorf("ALERTMANAGER_BASE_PATH environment variable is required and unset")
	}

	client, clientErr := httptransport.TLSClient(httptransport.TLSClientOptions{})
	if clientErr != nil {
		return nil, clientErr
	}

	return alertmanager.New(httptransport.NewWithClient(alertManagerHost, alertManagerBasePath+"/api/v2/", []string{"https"}, client), nil), nil
}

func main() {
	// TODO: Automatically determine how we were triggered
	// This looks horrible: https://gist.github.com/jeshan/52cb021fd20d871c56ad5ce6d2654d7b
	if _, present := os.LookupEnv("SNS_INPUT"); present {
		lambda.Start(SNSHandler)
	} else if _, present := os.LookupEnv("EVENTBRIDGE_INPUT"); present {
		lambda.Start(EventBridgeHandler)
	} else {
		lambda.Start(ScrapeHandler)
	}
}
