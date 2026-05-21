package validator

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
)

var (
	v       *validator.Validate
	once    sync.Once
	iranRe  = regexp.MustCompile(`^09\d{9}$`)
)

// instance singleton validator
func instance() *validator.Validate {
	once.Do(func() {
		v = validator.New()
		// custom: iran_mobile
		_ = v.RegisterValidation("iran_mobile", validateIranMobile)
	})
	return v
}

// validateIranMobile فرمت 09xxxxxxxxx (۱۱ رقم)
// قبل از validation، اگر +98/0098/98 باشد، normalize می‌شود
func validateIranMobile(fl validator.FieldLevel) bool {
	s := strings.TrimSpace(fl.Field().String())
	// normalize برای validation
	switch {
	case strings.HasPrefix(s, "+98"):
		s = "0" + s[3:]
	case strings.HasPrefix(s, "0098"):
		s = "0" + s[4:]
	case strings.HasPrefix(s, "98") && len(s) == 12:
		s = "0" + s[2:]
	case strings.HasPrefix(s, "9") && len(s) == 10:
		s = "0" + s
	}
	return iranRe.MatchString(s)
}

// ValidationErrors نگاشت field → message
type ValidationErrors map[string]string

// Validate انجام validation و برگرداندن خطای ساختاریافته
// nil یعنی موفق
func Validate(s interface{}) ValidationErrors {
	err := instance().Struct(s)
	if err == nil {
		return nil
	}

	out := ValidationErrors{}
	if validationErrors, ok := err.(validator.ValidationErrors); ok {
		for _, e := range validationErrors {
			field := strings.ToLower(e.Field())
			out[field] = friendlyMessage(e)
		}
	} else {
		out["_"] = err.Error()
	}
	return out
}

func friendlyMessage(e validator.FieldError) string {
	field := strings.ToLower(e.Field())
	switch e.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", field)
	case "email":
		return "invalid email format"
	case "iran_mobile":
		return "invalid Iran mobile number — use 09xxxxxxxxx"
	case "min":
		return fmt.Sprintf("%s must be at least %s characters", field, e.Param())
	case "max":
		return fmt.Sprintf("%s must be at most %s characters", field, e.Param())
	case "len":
		return fmt.Sprintf("%s must be exactly %s characters", field, e.Param())
	case "numeric":
		return fmt.Sprintf("%s must contain only digits", field)
	case "uuid", "uuid4":
		return fmt.Sprintf("%s must be a valid UUID", field)
	case "oneof":
		return fmt.Sprintf("%s must be one of: %s", field, e.Param())
	default:
		return fmt.Sprintf("%s is invalid (%s)", field, e.Tag())
	}
}

// NormalizePhone — برای استفاده داخلی usecase پس از validation
// ورودی validated را به فرمت 09xxxxxxxxx در می‌آورد
func NormalizePhone(phone string) string {
	phone = strings.TrimSpace(phone)
	switch {
	case strings.HasPrefix(phone, "+98"):
		return "0" + phone[3:]
	case strings.HasPrefix(phone, "0098"):
		return "0" + phone[4:]
	case strings.HasPrefix(phone, "98") && len(phone) == 12:
		return "0" + phone[2:]
	case strings.HasPrefix(phone, "9") && len(phone) == 10:
		return "0" + phone
	default:
		return phone
	}
}
