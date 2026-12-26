package main

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/go-openapi/strfmt"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
	"github.com/prometheus/alertmanager/api/v2/models"
	"github.com/stretchr/testify/assert"
)

func TestProcessAlarmFromSNS(t *testing.T) {
	cases := []struct {
		accountAlias   string
		alarmDescriber func(t *testing.T) AlarmDescriber
		alertSender    func(t *testing.T) AlertSender
		payload        events.CloudWatchAlarmSNSPayload
		expectErr      error
	}{
		{
			accountAlias: "test-account",
			alarmDescriber: func(t *testing.T) AlarmDescriber {
				return mockAlarmDescriber{
					describeAlarms: DescribeAlarmsThatAlwaysFails(t),
					listTagsForResource: func(ctx context.Context, input *cloudwatch.ListTagsForResourceInput, opts ...func(*cloudwatch.Options)) (*cloudwatch.ListTagsForResourceOutput, error) {
						t.Helper()

						if input.ResourceARN == nil {
							t.Fatal("ListTagsForResource called with nil ARN")
						}
						if *input.ResourceARN != "arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm" {
							t.Fatalf("ListTagsForResource called with unexpected ARN %v", *input.ResourceARN)
						}

						return &cloudwatch.ListTagsForResourceOutput{
							Tags: []types.Tag{
								types.Tag{
									Key:   aws.String("Tag1"),
									Value: aws.String("Tag1Value"),
								},
								types.Tag{
									Key:   aws.String("somerandomtag"),
									Value: aws.String("somevalue"),
								},
							},
						}, nil
					},
				}
			},
			alertSender: func(t *testing.T) AlertSender {
				return mockAlertSender(func(params *alert.PostAlertsParams, opts ...alert.ClientOption) (*alert.PostAlertsOK, error) {
					t.Helper()

					assert.Equalf(t, models.PostableAlert{
						Annotations: models.LabelSet{
							"cw_alarm_actions":        "",
							"cw_alarm_previous_state": "OK",
							"cw_alarm_state":          "ALARM",
							"cw_comparisonoperator":   "GreaterThanOrEqualToThreshold",
							"cw_discoverymethod":      "sns",
							"cw_evaluationperiods":    "2",
							"cw_metric_unit":          "",
							"cw_period":               "60",
							"cw_statistic":            "SUM",
							"cw_threshold":            "10.000000",
							"cw_transition_reason":    "Test reason",
							"description":             "Alarm description",
						},
						EndsAt:   strfmt.DateTime(mockClock().Add(time.Minute * 5)),
						StartsAt: StringToDateTime("2021-08-06T18:22:43.148+00:00"),
						Alert: models.Alert{
							Labels: models.LabelSet{
								"AlarmARN":             "arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm",
								"alertname":            "cloudwatch-test-alarm",
								"aws_account":          "test-account",
								"aws_account_id":       "11112222",
								"aws_region":           "zz-east-1",
								"cw_dim_SomeDimension": "SomeValue",
								"cw_metric":            "Invocations",
								"cw_namespace":         "AWS/Lambda",
								"source":               "cloudwatch-alarms",
								"tag_Tag1":             "Tag1Value",
								"tag_somerandomtag":    "somevalue",
							},
						},
					}, *params.Alerts[0], "alert was not as expected")

					return nil, nil
				})
			},
			payload: events.CloudWatchAlarmSNSPayload{
				AlarmName:        "test-alarm",
				AlarmDescription: "Alarm description",
				AWSAccountID:     "11112222",
				NewStateValue:    "ALARM",
				NewStateReason:   "Test reason",
				StateChangeTime:  "2021-08-06T18:22:43.148+0000",
				Region:           "zz-east-1",
				AlarmARN:         "arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm",
				OldStateValue:    "OK",
				Trigger: events.CloudWatchAlarmTrigger{
					MetricName:    "Invocations",
					Namespace:     "AWS/Lambda",
					StatisticType: "Statistic",
					Statistic:     "SUM",
					Dimensions: []events.CloudWatchDimension{
						events.CloudWatchDimension{
							Name:  "SomeDimension",
							Value: "SomeValue",
						},
					},
					Period:                           60,
					EvaluationPeriods:                2,
					ComparisonOperator:               "GreaterThanOrEqualToThreshold",
					Threshold:                        10,
					TreatMissingData:                 "- TreatMissingData:                    missing",
					EvaluateLowSampleCountPercentile: "",
				},
			},
			expectErr: nil,
		},
		{
			accountAlias: "test-account",
			alarmDescriber: func(t *testing.T) AlarmDescriber {
				return mockAlarmDescriber{
					describeAlarms: DescribeAlarmsThatAlwaysFails(t),
					listTagsForResource: func(ctx context.Context, input *cloudwatch.ListTagsForResourceInput, opts ...func(*cloudwatch.Options)) (*cloudwatch.ListTagsForResourceOutput, error) {
						t.Helper()

						if input.ResourceARN == nil {
							t.Fatal("ListTagsForResource called with nil ARN")
						}
						if *input.ResourceARN != "arn:aws:cloudwatch:zz-east-1:11112222:alarm:autoscaling-alarm" {
							t.Fatalf("ListTagsForResource called with unexpected ARN %v", *input.ResourceARN)
						}

						return &cloudwatch.ListTagsForResourceOutput{
							Tags: []types.Tag{
								types.Tag{
									Key:   aws.String("Tag1"),
									Value: aws.String("Tag1Value"),
								},
								types.Tag{
									Key:   aws.String("AlarmClass"),
									Value: aws.String("autoscaling"),
								},
							},
						}, nil
					},
				}
			},
			alertSender: func(t *testing.T) AlertSender {
				return mockAlertSender(func(params *alert.PostAlertsParams, opts ...alert.ClientOption) (*alert.PostAlertsOK, error) {
					t.Helper()

					t.Fatal("No alerts should be sent")

					return nil, nil
				})
			},
			payload: events.CloudWatchAlarmSNSPayload{
				AlarmName:        "test-alarm",
				AlarmDescription: "Alarm description",
				AWSAccountID:     "11112222",
				NewStateValue:    "ALARM",
				NewStateReason:   "Test reason",
				StateChangeTime:  "2021-08-06T18:22:43.148+0000",
				Region:           "zz-east-1",
				AlarmARN:         "arn:aws:cloudwatch:zz-east-1:11112222:alarm:autoscaling-alarm",
				OldStateValue:    "OK",
				Trigger: events.CloudWatchAlarmTrigger{
					MetricName:    "Invocations",
					Namespace:     "AWS/Lambda",
					StatisticType: "Statistic",
					Statistic:     "SUM",
					//Unit: nil,
					//Dimensions: [],
					Period:                           60,
					EvaluationPeriods:                2,
					ComparisonOperator:               "GreaterThanOrEqualToThreshold",
					Threshold:                        10,
					TreatMissingData:                 "- TreatMissingData:                    missing",
					EvaluateLowSampleCountPercentile: "",
				},
			},
			expectErr: nil,
		},
	}

	for i, tt := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			err := ProcessAlarmFromSNS(tt.payload, tt.alarmDescriber(t), AccountDescriberWithAlias(t, tt.accountAlias), tt.alertSender(t), mockClock)

			if tt.expectErr == nil {
				if err != nil {
					t.Fatalf("did not expect an error, got %v", err)
				}
			} else {
				if err.Error() != tt.expectErr.Error() {
					t.Fatalf("expected error %v, got %v", tt.expectErr, err)
				}
			}
		})
	}
}
