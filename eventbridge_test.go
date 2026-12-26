package main

import (
	"context"
	"encoding/json"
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

func TestProcessAlarmFromEventBridge(t *testing.T) {
	cases := []struct {
		accountAlias   string
		alarmDescriber func(t *testing.T) AlarmDescriber
		alertSender    func(t *testing.T) AlertSender
		event          events.CloudWatchEvent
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
							"cw_comparisonoperator":   "",
							"cw_discoverymethod":      "eventbridge",
							"cw_evaluationperiods":    "0",
							"cw_metric_unit":          "",
							"cw_period":               "300",
							"cw_statistic":            "Average",
							"cw_threshold":            "0.000000",
							"cw_transition_reason":    "Threshold Crossed: 1 out of the last 1 datapoints [99.50160229693434 (02/10/19 16:59:00)] was greater than the threshold (50.0) (minimum 1 datapoint for OK -> ALARM transition).",
							"description":             "Goes into alarm when server CPU utilization is too high!",
						},
						EndsAt:   strfmt.DateTime(mockClock().Add(time.Minute * 5)),
						StartsAt: StringToDateTime("2019-10-02T17:04:40.989+0000"),
						Alert: models.Alert{
							Labels: models.LabelSet{
								"AlarmARN":          "arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm",
								"alertname":         "cloudwatch-ServerCpuTooHigh",
								"aws_account":       "test-account",
								"aws_account_id":    "11112222",
								"aws_region":        "zz-east-1",
								"cw_dim_InstanceId": "i-12345678901234567",
								"cw_metric":         "CPUUtilization",
								"cw_namespace":      "AWS/EC2",
								"source":            "cloudwatch-alarms",
								"tag_Tag1":          "Tag1Value",
								"tag_somerandomtag": "somevalue",
							},
						},
					}, *params.Alerts[0], "alert was not as expected")

					return nil, nil
				})
			},
			event: events.CloudWatchEvent{
				AccountID: "11112222",
				Detail: json.RawMessage(`{
        "alarmName": "ServerCpuTooHigh",
        "configuration": {
            "description": "Goes into alarm when server CPU utilization is too high!",
            "metrics": [
                {
                    "id": "30b6c6b2-a864-43a2-4877-c09a1afc3b87",
                    "metricStat": {
                        "metric": {
                            "dimensions": {
                                "InstanceId": "i-12345678901234567"
                            },
                            "name": "CPUUtilization",
                            "namespace": "AWS/EC2"
                        },
                        "period": 300,
                        "stat": "Average"
                    },
                    "returnData": true
                }
            ]
        },
        "previousState": {
            "reason": "Threshold Crossed: 1 out of the last 1 datapoints [0.0666851903306472 (01/10/19 13:46:00)] was not greater than the threshold (50.0) (minimum 1 datapoint for ALARM -> OK transition).",
            "reasonData": "{\"version\":\"1.0\",\"queryDate\":\"2019-10-01T13:56:40.985+0000\",\"startDate\":\"2019-10-01T13:46:00.000+0000\",\"statistic\":\"Average\",\"period\":300,\"recentDatapoints\":[0.0666851903306472],\"threshold\":50.0}",
            "timestamp": "2019-10-01T13:56:40.987+0000",
            "value": "OK"
        },
        "state": {
            "reason": "Threshold Crossed: 1 out of the last 1 datapoints [99.50160229693434 (02/10/19 16:59:00)] was greater than the threshold (50.0) (minimum 1 datapoint for OK -> ALARM transition).",
            "reasonData": "{\"version\":\"1.0\",\"queryDate\":\"2019-10-02T17:04:40.985+0000\",\"startDate\":\"2019-10-02T16:59:00.000+0000\",\"statistic\":\"Average\",\"period\":300,\"recentDatapoints\":[99.50160229693434],\"threshold\":50.0}",
            "timestamp": "2019-10-02T17:04:40.989+0000",
            "value": "ALARM"
        }
    }`),
				Resources: []string{"arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm"},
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
			event: events.CloudWatchEvent{
				AccountID: "11112222",
				Detail: json.RawMessage(`{
        "alarmName": "ServerCpuTooHigh",
        "configuration": {
            "description": "Goes into alarm when server CPU utilization is too high!",
            "metrics": [
                {
                    "id": "30b6c6b2-a864-43a2-4877-c09a1afc3b87",
                    "metricStat": {
                        "metric": {
                            "dimensions": {
                                "InstanceId": "i-12345678901234567"
                            },
                            "name": "CPUUtilization",
                            "namespace": "AWS/EC2"
                        },
                        "period": 300,
                        "stat": "Average"
                    },
                    "returnData": true
                }
            ]
        },
        "previousState": {
            "reason": "Threshold Crossed: 1 out of the last 1 datapoints [0.0666851903306472 (01/10/19 13:46:00)] was not greater than the threshold (50.0) (minimum 1 datapoint for ALARM -> OK transition).",
            "reasonData": "{\"version\":\"1.0\",\"queryDate\":\"2019-10-01T13:56:40.985+0000\",\"startDate\":\"2019-10-01T13:46:00.000+0000\",\"statistic\":\"Average\",\"period\":300,\"recentDatapoints\":[0.0666851903306472],\"threshold\":50.0}",
            "timestamp": "2019-10-01T13:56:40.987+0000",
            "value": "OK"
        },
        "state": {
            "reason": "Threshold Crossed: 1 out of the last 1 datapoints [99.50160229693434 (02/10/19 16:59:00)] was greater than the threshold (50.0) (minimum 1 datapoint for OK -> ALARM transition).",
            "reasonData": "{\"version\":\"1.0\",\"queryDate\":\"2019-10-02T17:04:40.985+0000\",\"startDate\":\"2019-10-02T16:59:00.000+0000\",\"statistic\":\"Average\",\"period\":300,\"recentDatapoints\":[99.50160229693434],\"threshold\":50.0}",
            "timestamp": "2019-10-02T17:04:40.989+0000",
            "value": "ALARM"
        }
    }`),
				Resources: []string{"arn:aws:cloudwatch:zz-east-1:11112222:alarm:autoscaling-alarm"},
			},
			expectErr: nil,
		},
	}

	for i, tt := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			err := ProcessAlarmFromEventBridge(tt.event, tt.alarmDescriber(t), AccountDescriberWithAlias(t, tt.accountAlias), tt.alertSender(t), mockClock)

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
