package config

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 的权限位只反映只读属性，必须在已打开的文件上检查实际访问控制表。
func privateConfig(file *os.File, _ os.FileInfo) bool {
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !trustedPrincipal(owner, user.User.Sid) {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil {
			return false
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		// 未识别的授权项不能证明配置仅供运行账号及系统管理主体访问。
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			!trustedPrincipal((*windows.SID)(unsafe.Pointer(&ace.SidStart)), user.User.Sid) {
			return false
		}
	}
	return true
}

func trustedPrincipal(sid, user *windows.SID) bool {
	return sid.Equals(user) || sid.IsWellKnown(windows.WinLocalSystemSid) ||
		sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}
