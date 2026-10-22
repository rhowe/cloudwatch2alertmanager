package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
	"github.com/prometheus/alertmanager/api/v2/models"
)

func ProcessAlarmFromSNS(payload events.CloudWatchAlarmSNSPayload, cw AlarmDescriber, account AccountDescriber, alertmanager AlertSender, clock Clock) error {
	stateUpdatedTimestamp, timeParseErr := time.Parse("2006-01-02T15:04:05.000-0700", payload.StateChangeTime)
	if timeParseErr != nil {
		return timeParseErr
	}

	dimensions := make(map[string]string)
	for _, dimension := range payload.Trigger.Dimensions {
		dimensions[dimension.Name] = dimension.Value
	}

	postableAlert, convErr := AlarmToPostableAlert(&Alarm{
		ARN:                       payload.AlarmARN,
		AWSAccountID:              payload.AWSAccountID,
		Description:               payload.AlarmDescription,
		DiscoveryMethod:           "sns",
		Name:                      payload.AlarmName,
		NewStateReason:            payload.NewStateReason,
		OldStateValue:             types.StateValue(payload.OldStateValue),
		StateValue:                types.StateValue(payload.NewStateValue),
		StateUpdatedTimestamp:     &stateUpdatedTimestamp,
		TriggerComparisonOperator: payload.Trigger.ComparisonOperator,
		TriggerDimensions:         dimensions,
		TriggerEvaluationPeriods:  payload.Trigger.EvaluationPeriods,
		TriggerMetric:             payload.Trigger.MetricName,
		TriggerNamespace:          payload.Trigger.Namespace,
		TriggerPeriod:             payload.Trigger.Period,
		TriggerStatistic:          payload.Trigger.Statistic,
		TriggerThreshold:          payload.Trigger.Threshold,
	}, cw, account, clock)
	if convErr != nil {
		return convErr
	}

	if postableAlert != nil {
		_, postErr := alertmanager.PostAlerts(alert.NewPostAlertsParams().WithAlerts(models.PostableAlerts{postableAlert}))
		return postErr
	}

	return nil
}

func SNSHandler(ctx context.Context, snsEvent events.SNSEvent) (string, error) {
	config, initErr := config.LoadDefaultConfig(context.Background())
	if initErr != nil {
		return "Failed to initialise AWS SDK config", initErr
	}

	alertmanager, clientErr := AlertmanagerClient()
	if clientErr != nil {
		return "Failed to initialise an Alertmanager client", clientErr
	}

	snsMessage := snsEvent.Records[0].SNS.Message

	var payload events.CloudWatchAlarmSNSPayload
	if err := json.Unmarshal([]byte(snsMessage), &payload); err != nil {
		return "Unable to decode SNS message as a Cloudwatch Alarm", fmt.Errorf("could not unmarshal event. details: %v", err)
	}

	return "Done", ProcessAlarmFromSNS(payload, cloudwatch.NewFromConfig(config), iam.NewFromConfig(config), alertmanager.Alert, time.Now)
}
