package usecase_test

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"testing"
)

func TestQualityCriteriaAndEvaluation(t *testing.T) {
	min, max := dec("1.25"), dec("2.5")
	template := domain.QualityTemplate{Criteria: []domain.QualityCriterion{{Key: "size", Name: "اندازه", Type: "number", Minimum: &min, Maximum: &max}, {Key: "look", Name: "ظاهر", Type: "boolean"}, {Key: "color", Name: "رنگ", Type: "choice", Options: []string{"white", "black"}, AcceptedValues: []string{"white"}}}}
	input := []domain.QualityMeasurement{{Key: "size", Value: "1.25"}, {Key: "look", Value: "true"}, {Key: "color", Value: "white"}}
	result, err := usecase.EvaluateQuality(template, input)
	if err != nil || result != "pass" {
		t.Fatal(result, err)
	}
	input[0].Value = "1.2499"
	result, err = usecase.EvaluateQuality(template, input)
	if err != nil || result != "fail" {
		t.Fatal(result, err)
	}
	input[0].Value = "not-number"
	if _, err := usecase.EvaluateQuality(template, input); err == nil {
		t.Fatal("non-number accepted")
	}
	input[0].Value = "2"
	input[2].Value = "red"
	if _, err := usecase.EvaluateQuality(template, input); err == nil {
		t.Fatal("unknown choice accepted")
	}
	if _, err := usecase.EvaluateQuality(template, input[:2]); err == nil {
		t.Fatal("missing criterion accepted")
	}
	template.Criteria[1].Key = "size"
	if err := usecase.ValidateQualityCriteria(template.Criteria); err == nil {
		t.Fatal("duplicate criteria accepted")
	}
}
