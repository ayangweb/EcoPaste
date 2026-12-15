//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

const settingsPermissionRowHeight = 44.0

func (v *SettingsView) addPermission(content objc.ID, y float64, titleKey, detailKey i18n.Key, action string) objc.ID {
	const controlGap = 12.0
	pill := v.newPermissionPill(titleKey, detailKey, action, y)
	pillState := permissionPills[pill]
	titleWidth := send[CGRect](pillState.container, sel("frame")).Origin.X -
		(settingsContentX + settingsRowInset) - controlGap
	centerY := y + settingsPermissionRowHeight/2

	content.Send(sel("addSubview:"), pillState.container)
	pillState.container.Send(sel("release"))

	titleLabel := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(titleKey)))
	titleLabel.Send(sel("setFont:"), systemFont(13))
	titleLabel.Send(sel("setLineBreakMode:"), int64(4))
	titleLabel.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: centerY - 9},
		Size:   CGSize{Width: max(1, titleWidth), Height: 18},
	})
	content.Send(sel("addSubview:"), titleLabel)
	v.bindString(titleLabel, titleKey)
	v.addInfoAfterText(content, settingsContentX+settingsRowInset, centerY,
		titleKey, systemFont(13), detailKey)
	return pill
}

func (v *SettingsView) refreshPermissionLabels() {
	state := PermissionStatuses()
	v.setPermissionStatus(v.accessibilityStatus, state.Accessibility)
	v.setPermissionStatus(v.fullDiskStatus, state.FullDiskAccess)
}

func (v *SettingsView) setPermissionStatus(control objc.ID, status core.PermissionStatus) {
	if pill := permissionPills[control]; pill != nil {
		pill.apply(status)
	}
}
