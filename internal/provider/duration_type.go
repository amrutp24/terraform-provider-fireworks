package provider

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.StringTypable                    = durationType{}
	_ basetypes.StringValuableWithSemanticEquals = durationValue{}
)

// durationType is a string holding a duration such as "10m" or "600s". Two
// spellings of the same length of time are semantically equal, so the value a
// user wrote is kept when the API reports it back in seconds.
type durationType struct {
	basetypes.StringType
}

func (t durationType) Equal(o attr.Type) bool {
	_, ok := o.(durationType)
	return ok
}

func (t durationType) String() string {
	return "durationType"
}

func (t durationType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return durationValue{StringValue: in}, nil
}

func (t durationType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", attrValue)
	}
	return durationValue{StringValue: stringValue}, nil
}

func (t durationType) ValueType(context.Context) attr.Value {
	return durationValue{}
}

type durationValue struct {
	basetypes.StringValue
}

func newDurationValue(s string) durationValue {
	return durationValue{StringValue: basetypes.NewStringValue(s)}
}

func newDurationNull() durationValue {
	return durationValue{StringValue: basetypes.NewStringNull()}
}

func (v durationValue) Type(context.Context) attr.Type {
	return durationType{}
}

func (v durationValue) Equal(o attr.Value) bool {
	other, ok := o.(durationValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

func (v durationValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	other, ok := newValuable.(durationValue)
	if !ok {
		return false, nil
	}
	a, errA := time.ParseDuration(v.ValueString())
	b, errB := time.ParseDuration(other.ValueString())
	return errA == nil && errB == nil && a == b, nil
}

// seconds parses the value and returns it in whole seconds. The API only
// accepts whole-second durations.
func (v durationValue) seconds() (int64, error) {
	d, err := time.ParseDuration(v.ValueString())
	if err != nil {
		return 0, fmt.Errorf("%q is not a duration; use a form like \"30s\", \"10m\" or \"1h\"", v.ValueString())
	}
	if d < 0 || d%time.Second != 0 {
		return 0, fmt.Errorf("%q must be a whole, non-negative number of seconds", v.ValueString())
	}
	return int64(d / time.Second), nil
}

// wire returns the protobuf duration form the API expects, e.g. "600s". It is
// only called on values that passed validation.
func (v durationValue) wire() string {
	secs, err := v.seconds()
	if err != nil {
		return v.ValueString()
	}
	return strconv.FormatInt(secs, 10) + "s"
}

// set reports whether the value is known and non-null.
func (v durationValue) set() bool {
	return !v.IsNull() && !v.IsUnknown()
}
