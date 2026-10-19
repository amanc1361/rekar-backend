package usecase

// آمار ماژول‌ها برای داشبورد مدیر پلتفرم

type ModuleStatsData struct {
	// MRR — درآمد ماهانه‌ی تکرارشونده
	MRR           int64
	PayingTenants int
	TrialTenants  int
	ExpiringSoon  int
	TopModules    []ModuleAdoption
}

type ModuleAdoption struct {
	Code        string
	Name        string
	TenantCount int
}
