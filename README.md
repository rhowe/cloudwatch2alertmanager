# Cloudwatch to Prometheus Alertmanager bridge

This is an AWS Lambda function which bridges your Cloudwatch alarms into
Prometheus Alertmanager.

# Configuration

Set the `ALERTMANAGER_HOST` environment variable to the hostname of your
alertmanager instance. Connections are always made over HTTPS.

Set the `ALERTMANAGER_BASE_PATH` environment variable to the base path of your
alertmanager instance.

## Operating mode

The lambda operates in two modes and you will want both.

### Event-driven mode

Triggered either via SNS or Eventbridge, whenever an alarm changes state,
alertmanager will get told.

Eventbridge needs no additional configuration - any Cloudwatch alarm
changing state will trigger an eventbridge alert. If you wish to use SNS
instead, the alarms need to be configured to post to SNS.

Set either the `SNS_INPUT` or `EVENTBRIDGE_INPUT` environment variables to
select an event-driven mode.

### Scheduled scrape

Alertmanager alerts will self-clear if they aren't kept alive. To avoid,
this, the Lambda should be run on a regular schedule. It will enumerate all
currently-firing alarms and ensure Alertmanager is informed.

This is the mode the lambda will operate in if neither the `SNS_INPUT` or
`EVENTBRIDGE_INPUT` environment variables are set.

# IAM requirements

The number of AWS API calls is kept to a minimum to avoid ratelimiting causing
a lack of observability.

## account:ListAccountAliases

In order to determine the AWS account alias, `account:ListAccountAliases` is
required. This can be avoided by setting the `LABEL_aws_account` environment
variable.

## cloudwatch:ListTagsForResource

AWS tags on the alarm are translated to labels on the alert. This permission is
required in order to obtain the alarm's tags.

# Selecting which alarms get forwarded

If you only wish to forward alarms with a specific tag, set the `REQUIRED_TAG`
environment variable. Only alarms which have a tag with a matching key will be
forwarded to Alertmanager.

Alarms with an autoscaling action are always ignored.

# Alert attributes and labels

Alertmanager alerts are annotated using attributes and labels. Traditionally,
these are taken from the Alertmanager configuration and the Prometheus metrics
which triggered the alert but Cloudwatch isn't Prometheus.

Instead, attributes of the alert are translated into attributes and labels on
the generated alert.

## Attributes

| Attribute name | Value |
| ---------------- | ----- |
| `cw_alarm_actions` | comma-separated list of the actions configured on the alarm |
| `cw_alarm_previous_state` | The previous state of the alarm |
| `cw_alarm_state` | The current state of the alarm |
| `cw_comparisonoperator` | The comparison operator used against the Cloudwatch metric behind the alarm |
| `cw_discoverymethod` | The mechanism by which the alarm was discovered. `scrape`, `sns`, or `eventbridge` |
| `cw_evaluationperiods` | The evaluation periods for the Cloudwatch alarm |
| `cw_metric_unit` | The unit of metric the alarm is monitoring |
| `cw_period` | The period used when evaluating the metric |
| `cw_statistic` | The metric statistic used when querying the metric |
| `cw_threshold` | The threshold at which the alert will fire |
| `cw_transition_reason` | The reason for the most recent state transition |
| `description` | The description associated with the alarm |

## Labels

| Label name | Value |
| ---------- | ----- |
| `alertname` | `cloudwatch-[alarm name]` |
| `AlarmARN` | The ARN of the Cloudwatch alarm |
| `cw_metric` | The metric which the alarm is based on |
| `cw_namespace` | The metric namespace of the metric the alarm is based on |
| `source` | `cloudwatch-alarms` |
| `aws_account` | The alias of the AWS account the Lambda function is in, or the value of the `LABEL_aws_account` environment variable. |
| `aws_account_id` | The AWS account ID of the alarm |
| `aws_region` | The AWS region of the alarm |
| `tag_[tagname]` | The value of the given AWS tag on the alarm |
| `cw_dim_[dimensionname]` | The value of the dimension in the metric query behind the alarm |

## Additional labels controlled by environment variables

In addition to the labels taken from the AWS account and alarm event, you can
add arbitrary labels via environment variables.

Note that it is important to keep the environment variables the same across
both deployments of the lambda or you will experience labels randomly
disappearing and reappearing on your alerts.

To add a label `foo` with value `bar`, set the environment variable `LABEL_foo`
to `bar`.
