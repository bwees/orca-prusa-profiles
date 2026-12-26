package condition

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type environment map[string]any

func (e environment) Lookup(name string, index int) (any, error) {
	value, found := e[name]
	if !found {
		return nil, fmt.Errorf("unknown variable %q", name)
	}
	if list, isList := value.([]float64); isList {
		return list[max(index, 0)], nil
	}
	return value, nil
}

func (e environment) Call(function string, argument *Expression) (bool, error) {
	return argument.Evaluate(e)
}

func TestEvaluate(t *testing.T) {
	values := environment{"notes": "A\nMODEL_ONE", "nozzle": []float64{0.4, 0.6}, "single": 1.0, "name": "one"}
	for source, expected := range map[string]bool{
		"":                                      true,
		"notes=~/.*MODEL_ONE.*/":                true,
		"notes=~/MODEL_ONE/":                    false,
		"notes!~/.*MODEL_(TWO|THREE).*/":        true,
		"nozzle[1]==0.6 and nozzle!=0.6":        true,
		"nozzle[0]>=0.5 or ! (name==\"two\")":   true,
		"single && not (name=='one' || single)": false,
		"any(nozzle[0] < 0.4)":                  false,
	} {
		actual, err := Evaluate(source, values)
		require.NoError(t, err, source)
		assert.Equal(t, expected, actual, source)
	}
	for _, source := range []string{"missing==1", "name > 1", "nozzle[0] =="} {
		_, err := Evaluate(source, values)
		assert.Error(t, err, source)
	}
}
