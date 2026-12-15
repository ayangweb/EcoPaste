package ui

import (
	"context"
	"errors"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

type noticeCommands interface {
	Command(string, any)
}

// windowNotices keeps feedback bound to the view that started the action.
// Commands preserve repeated events, unlike a string signal with equal values.
type windowNotices struct {
	ctx         context.Context
	target      noticeCommands
	permissions PermissionRequests
}

func newWindowNotices(cx *core.Scope, target noticeCommands) *windowNotices {
	return &windowNotices{ctx: cx.Context(), target: target}
}

func (n *windowNotices) show(notice macos.Notice) {
	if n == nil || n.ctx.Err() != nil || n.target == nil {
		return
	}
	n.target.Command("notice", notice)
}

func (n *windowNotices) failure(title i18n.Key, err error) {
	n.failureWithAction("", title, err, nil)
}

func (n *windowNotices) failureWithAction(id string, title i18n.Key, err error, action *macos.NoticeAction) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	n.show(macos.Notice{ID: id, Kind: macos.NoticeError, Title: i18n.T(title), Message: err.Error(), Action: action})
}

func (n *windowNotices) success(title i18n.Key) {
	n.show(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(title)})
}

func (n *windowNotices) fullDiskAccessRequired() {
	n.failureWithAction("full-disk-access-permission", i18n.NoticePreviewFailed,
		i18n.Error(i18n.ErrorFullDiskAccessPermission),
		n.permissionAction(core.PermissionFullDiskAccess))
}

// PermissionRequests lets application services own the system permission flow.
type PermissionRequests interface {
	RequestPermission(core.Permission, func(error))
}

func requestPermission(model PermissionRequests, permission core.Permission, notices *windowNotices) {
	if model == nil || notices == nil || notices.ctx.Err() != nil {
		return
	}
	model.RequestPermission(permission, func(err error) {
		notices.failure(i18n.NoticePermissionFailed, err)
	})
}

func (n *windowNotices) permissionAction(permission core.Permission) *macos.NoticeAction {
	model := n.permissions
	return macos.NewNoticeAction(i18n.T(i18n.PermissionOpenSettings), func() {
		requestPermission(model, permission, n)
	})
}
