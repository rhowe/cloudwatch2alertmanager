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

func TestProcessAlarmsFromCloudwatch(t *testing.T) {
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
					describeAlarms: func(ctx context.Context, input *cloudwatch.DescribeAlarmsInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
						t.Helper()

						return &cloudwatch.DescribeAlarmsOutput{}, nil
					},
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

					assert.Equal(t, 1, len(params.Alerts))
					assert.Equalf(t, models.PostableAlert{
						Annotations: models.LabelSet{
							"aws_account_id":     "11112222",
							"cw_discoverymethod": "scrape",
							"description":        "Alarm description",
							"source":             "cloudwatch-alarms",
						},
						EndsAt:   strfmt.DateTime(mockClock().Add(time.Minute * 5)),
						StartsAt: StringToDateTime("2021-08-06T18:22:43.148+00:00"),
						Alert: models.Alert{
							Labels: models.LabelSet{
								"AlarmARN":          "arn:aws:cloudwatch:zz-east-1:11112222:alarm:test-alarm",
								"alertname":         "cloudwatch-test-alarm",
								"tag_Tag1":          "Tag1Value",
								"tag_somerandomtag": "somevalue",
							},
						},
					}, *params.Alerts[0], "alert was not as expected")

					return nil, nil
				})
			},
			expectErr: nil,
		},
	}

	for i, tt := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			err := ScrapeAlarms(tt.alarmDescriber(t), AccountDescriberWithAlias(t, tt.accountAlias), tt.alertSender(t), mockClock)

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
