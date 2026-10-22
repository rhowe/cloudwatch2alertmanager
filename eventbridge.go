package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
	"github.com/prometheus/alertmanager/api/v2/models"
)

type Configuration struct {
	Description string              `json:"description"`
	Metrics     []ConfigurationItem `json:"metrics"`
}

type ConfigurationItem struct {
	MetricStat MetricStat `json:"metricStat"`
	ReturnData bool       `json:"returnData"`
	Id         string     `json:"id"`
}

type State struct {
	Reason     string `json:"reason"`
	ReasonData string `json:"reasonData"`
	Value      string `json:"value"`
	Timestamp  string `json:"timestamp"`
}

type MetricStat struct {
	Metric Metric `json:"metric"`
	Period int64  `json:"period"`
	Stat   string `json:"stat"`
}

type Metric struct {
	Dimensions map[string]string `json:"dimensions"`
	Namespace  string            `json:"namespace"`
	Name       string            `json:"name"`
}

type CloudWatchAlarmStateChange struct {
	Configuration Configuration `json:"configuration"`
	State         State         `json:"state"`
	PreviousState State         `json:"previousState"`
	AlarmName     string        `json:"alarmName"`
}

func ProcessAlarmFromEventBridge(event events.CloudWatchEvent, cw AlarmDescriber, iam AccountDescriber, alertmanager AlertSender, clock Clock) error {
	detail := CloudWatchAlarmStateChange{}
	if err := json.Unmarshal(event.Detail, &detail); err != nil {
		return err
	}

	stateUpdatedTimestamp, timeParseErr := time.Parse("2006-01-02T15:04:05.000-0700", detail.State.Timestamp)
	if timeParseErr != nil {
		return timeParseErr
	}

	postableAlert, convErr := AlarmToPostableAlert(&Alarm{
		ARN:                   event.Resources[0],
		AWSAccountID:          event.AccountID,
		Description:           detail.Configuration.Description,
		DiscoveryMethod:       "eventbridge",
		Name:                  detail.AlarmName,
		NewStateReason:        detail.State.Reason,
		OldStateValue:         types.StateValue(detail.PreviousState.Value),
		StateValue:            types.StateValue(detail.State.Value),
		StateUpdatedTimestamp: &stateUpdatedTimestamp,
		//TriggerComparisonOperator: ,
		TriggerDimensions: detail.Configuration.Metrics[0].MetricStat.Metric.Dimensions,
		//TriggerEvaluationPeriods: ,
		TriggerMetric:    detail.Configuration.Metrics[0].MetricStat.Metric.Name,
		TriggerNamespace: detail.Configuration.Metrics[0].MetricStat.Metric.Namespace,
		TriggerPeriod:    detail.Configuration.Metrics[0].MetricStat.Period,
		TriggerStatistic: detail.Configuration.Metrics[0].MetricStat.Stat,
		//TriggerThreshold: ,
	}, cw, iam, clock)
	if convErr != nil {
		return convErr
	}

	if postableAlert != nil {
		_, postErr := alertmanager.PostAlerts(alert.NewPostAlertsParams().WithAlerts(models.PostableAlerts{postableAlert}))
		return postErr
	}

	return nil
}

func EventBridgeHandler(ctx context.Context, cwEvent events.CloudWatchEvent) (string, error) {
	config, initErr := config.LoadDefaultConfig(context.Background())
	if initErr != nil {
		return "Failed to initialise AWS SDK config", initErr
	}

	alertmanager, clientErr := AlertmanagerClient()
	if clientErr != nil {
		return "Failed to initialise an Alertmanager client", clientErr
	}

	return "Done", ProcessAlarmFromEventBridge(cwEvent, cloudwatch.NewFromConfig(config), iam.NewFromConfig(config), alertmanager.Alert, time.Now)
}
