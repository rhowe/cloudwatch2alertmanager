package main

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
	"github.com/prometheus/alertmanager/api/v2/models"
)

func MetricAlarmToAlarm(alarm *types.MetricAlarm) *Alarm {
	var description string
	if alarm.AlarmDescription == nil {
		description = ""
	} else {
		description = *alarm.AlarmDescription
	}

	dimensions := make(map[string]string)
	for _, dimension := range alarm.Dimensions {
		dimensions[*dimension.Name] = *dimension.Value
	}

	return &Alarm{
		Actions:                   alarm.AlarmActions,
		ARN:                       *alarm.AlarmArn,
		Description:               description,
		DiscoveryMethod:           "scrape",
		NewStateReason:            *alarm.StateReason,
		Name:                      *alarm.AlarmName,
		StateValue:                alarm.StateValue,
		StateUpdatedTimestamp:     alarm.StateUpdatedTimestamp,
		TriggerComparisonOperator: string(alarm.ComparisonOperator),
		TriggerDimensions:         dimensions,
		TriggerEvaluationPeriods:  int64(*alarm.EvaluationPeriods),
		TriggerMetric:             *alarm.MetricName,
		TriggerNamespace:          *alarm.Namespace,
		TriggerPeriod:             int64(*alarm.Period),
		TriggerStatistic:          string(alarm.Statistic),
		TriggerThreshold:          *alarm.Threshold,
		Unit:                      alarm.Unit,
	}
}

func ScrapeAlarms(cw AlarmDescriber, iam AccountDescriber, alertmanager AlertSender, clock Clock) error {
	input := cloudwatch.DescribeAlarmsInput{
		StateValue: types.StateValueAlarm,
	}

	for {
		alarms, descErr := cw.DescribeAlarms(context.Background(), &input)

		if descErr != nil {
			return descErr
		}

		for _, alarm := range alarms.MetricAlarms {
			postableAlert, convErr := AlarmToPostableAlert(MetricAlarmToAlarm(&alarm), cw, iam, clock)
			if convErr != nil {
				return convErr
			}

			// TODO: Post alerts in one go rather than one at a time?
			if postableAlert != nil {
				if _, postErr := alertmanager.PostAlerts(alert.NewPostAlertsParams().WithAlerts(models.PostableAlerts{postableAlert})); postErr != nil {
					return postErr
				}
			}
		}

		if alarms.NextToken == nil {
			break
		}
		input.NextToken = alarms.NextToken
	}
	return nil
}

func ScrapeHandler(ctx context.Context) (string, error) {
	config, initErr := config.LoadDefaultConfig(context.Background())
	if initErr != nil {
		return "Failed to initialise AWS SDK config", initErr
	}

	alertmanager, clientErr := AlertmanagerClient()
	if clientErr != nil {
		return "Failed to initialise an Alertmanager client", clientErr
	}

	return "Done", ScrapeAlarms(cloudwatch.NewFromConfig(config), iam.NewFromConfig(config), alertmanager.Alert, time.Now)
}
