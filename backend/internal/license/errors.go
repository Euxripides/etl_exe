package license

var (
	ErrLicenseRequired    = &LicenseError{Code: "LICENSE_REQUIRED", Message: "当前设备未授权"}
	ErrInvalidFormat      = &LicenseError{Code: "INVALID_FORMAT", Message: "激活码格式错误"}
	ErrInvalidSignature   = &LicenseError{Code: "INVALID_SIGNATURE", Message: "激活码无效"}
	ErrExpired            = &LicenseError{Code: "EXPIRED", Message: "激活码已过期"}
	ErrNotYetValid        = &LicenseError{Code: "NOT_YET_VALID", Message: "激活码尚未生效"}
	ErrProductMismatch    = &LicenseError{Code: "PRODUCT_MISMATCH", Message: "激活码不适用于当前软件"}
	ErrFeatureNotIncluded = &LicenseError{Code: "FEATURE_NOT_INCLUDED", Message: "当前激活码未包含资金流向图功能"}
	ErrTimeAnomaly        = &LicenseError{Code: "TIME_ANOMALY", Message: "检测到系统时间异常"}
	ErrSaveFailed         = &LicenseError{Code: "SAVE_FAILED", Message: "授权写入失败，请检查权限"}
	ErrMachineMismatch    = &LicenseError{Code: "MACHINE_MISMATCH", Message: "当前设备与授权设备不匹配"}
	ErrAlreadyActivated   = &LicenseError{Code: "ALREADY_ACTIVATED", Message: "当前设备已激活"}
)
