package main

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/go-openapi/strfmt"
	"github.com/prometheus/alertmanager/api/v2/client/alert"
)

type mockAlarmDescriber struct {
	describeAlarms      func(ctx context.Context, input *cloudwatch.DescribeAlarmsInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error)
	listTagsForResource func(ctx context.Context, input *cloudwatch.ListTagsForResourceInput, opts ...func(*cloudwatch.Options)) (output *cloudwatch.ListTagsForResourceOutput, err error)
}

func (m mockAlarmDescriber) DescribeAlarms(ctx context.Context, input *cloudwatch.DescribeAlarmsInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
	return m.describeAlarms(ctx, input, optFns...)
}

func (m mockAlarmDescriber) ListTagsForResource(ctx context.Context, input *cloudwatch.ListTagsForResourceInput, opts ...func(*cloudwatch.Options)) (output *cloudwatch.ListTagsForResourceOutput, err error) {
	return m.listTagsForResource(ctx, input, opts...)
}

func DescribeAlarmsThatAlwaysFails(t *testing.T) func(ctx context.Context, in *cloudwatch.DescribeAlarmsInput, opts ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
	return func(ctx context.Context, in *cloudwatch.DescribeAlarmsInput, opts ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
		t.Helper()

		t.Fatalf("Cloudwatch DescribeAlarms API should not have been called")

		return nil, nil
	}
}

type mockAccountDescriber func(context.Context, *iam.ListAccountAliasesInput, ...func(*iam.Options)) (*iam.ListAccountAliasesOutput, error)

func (m mockAccountDescriber) ListAccountAliases(ctx context.Context, input *iam.ListAccountAliasesInput, optFns ...func(*iam.Options)) (*iam.ListAccountAliasesOutput, error) {
	return m(ctx, input, optFns...)
}

func AccountDescriberWithAlias(t *testing.T, alias string) AccountDescriber {
	return mockAccountDescriber(
		func(ctx context.Context, in *iam.ListAccountAliasesInput, opts ...func(*iam.Options)) (*iam.ListAccountAliasesOutput, error) {
			t.Helper()

			return &iam.ListAccountAliasesOutput{
				AccountAliases: []string{alias},
				IsTruncated:    false,
			}, nil
		},
	)
}

type mockAlertSender func(*alert.PostAlertsParams, ...alert.ClientOption) (*alert.PostAlertsOK, error)

func (m mockAlertSender) PostAlerts(params *alert.PostAlertsParams, opts ...alert.ClientOption) (*alert.PostAlertsOK, error) {
	return m(params)
}

func StringToDateTime(s string) strfmt.DateTime {
	res, _ := strfmt.ParseDateTime(s)
	return res
}

func mockClock() time.Time {
	return time.Date(2022, 3, 15, 18, 19, 23, 123000000, time.UTC)
}
