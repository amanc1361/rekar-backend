package domain

import (
	"time"

	"github.com/google/uuid"
)

// ── Employee Status ───────────────────────────────────────────────

type EmployeeGender string

const (
	GenderMale   EmployeeGender = "male"
	GenderFemale EmployeeGender = "female"
)

type MaritalStatus string

const (
	MaritalSingle   MaritalStatus = "single"
	MaritalMarried  MaritalStatus = "married"
	MaritalDivorced MaritalStatus = "divorced"
	MaritalWidowed  MaritalStatus = "widowed"
)

type EmployeeStatus string

const (
	EmployeeActive     EmployeeStatus = "active"
	EmployeeInactive   EmployeeStatus = "inactive"
	EmployeeTerminated EmployeeStatus = "terminated"
)

// ── Employee ──────────────────────────────────────────────────────

type Employee struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	PersonnelCode     string
	NationalID        string
	FirstName         string
	LastName          string
	FatherName        string
	BirthDate         *time.Time
	Gender            *EmployeeGender
	MaritalStatus     *MaritalStatus
	DependentCount    int
	ChildCount        int
	Phone             string
	Email             string
	Address           string
	BankName          string
	BankAccountNo     string
	BankSheba         string
	InsuranceNo       string
	TaxFileNo         string
	HireDate          time.Time
	TerminationDate   *time.Time
	TerminationReason string
	Status            EmployeeStatus
	DepartmentID      *uuid.UUID
	PositionID        *uuid.UUID
	Notes             string
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// نمایش
	DepartmentName string
	PositionTitle  string
	FullName       string
}

type CreateEmployeeInput struct {
	PersonnelCode  string
	NationalID     string
	FirstName      string
	LastName       string
	FatherName     string
	BirthDate      *time.Time
	Gender         *EmployeeGender
	MaritalStatus  *MaritalStatus
	DependentCount int
	ChildCount     int
	Phone          string
	Email          string
	Address        string
	BankName       string
	BankAccountNo  string
	BankSheba      string
	InsuranceNo    string
	TaxFileNo      string
	HireDate       time.Time
	DepartmentID   *uuid.UUID
	PositionID     *uuid.UUID
	Notes          string
}

type UpdateEmployeeInput struct {
	FirstName      string
	LastName       string
	FatherName     string
	BirthDate      *time.Time
	Gender         *EmployeeGender
	MaritalStatus  *MaritalStatus
	DependentCount int
	ChildCount     int
	Phone          string
	Email          string
	Address        string
	BankName       string
	BankAccountNo  string
	BankSheba      string
	InsuranceNo    string
	TaxFileNo      string
	DepartmentID   *uuid.UUID
	PositionID     *uuid.UUID
	Notes          string
}

type TerminateEmployeeInput struct {
	TerminationDate   time.Time
	TerminationReason string
}

type EmployeeListFilter struct {
	Status       *EmployeeStatus
	DepartmentID *uuid.UUID
	Search       string
	Page         int
	PerPage      int
}
