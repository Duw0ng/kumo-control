package remote

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode"
)

var (
	ErrUnreachable  = errors.New("SSH host unreachable")
	ErrAuth         = errors.New("SSH authentication failed")
	ErrTimeout      = errors.New("remote operation timed out")
	ErrDockerDenied = errors.New("Docker socket access denied")
)

type DockerError struct {
	Status int
	Reason string
}

func (e *DockerError) Error() string {
	return fmt.Sprintf("Docker rejected request (HTTP %d): %s", e.Status, e.Reason)
}

// Limit untrusted daemon diagnostics. Never pass raw SSH protocol messages,
// arbitrary response bodies, credentials or container logs to the client.
func cleanReason(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	runes := []rune(strings.TrimSpace(s))
	if len(runes) > 240 {
		runes = runes[:240]
	}
	return string(runes)
}
func timedOut(ctx context.Context, e error) bool {
	var ne net.Error
	return errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(e, context.DeadlineExceeded) || (errors.As(e, &ne) && ne.Timeout())
}
func ErrorInfo(e error) (code, message string) {
	var de *DockerError
	switch {
	case errors.Is(e, ErrTestRoom):
		return "test_room", ErrTestRoom.Error()
	case errors.Is(e, ErrTestStart):
		return "test_start", ErrTestStart.Error()
	case errors.Is(e, ErrTestBroken):
		return "test_broken", ErrTestBroken.Error()
	case errors.Is(e, ErrFirewallOn):
		return "firewall_on", ErrFirewallOn.Error()
	case errors.Is(e, ErrFirewallUndone):
		return "firewall_undone", ErrFirewallUndone.Error()
	case errors.Is(e, ErrUserName):
		return "linux_name", ErrUserName.Error()
	case errors.Is(e, ErrUserKey):
		return "linux_key", ErrUserKey.Error()
	case errors.Is(e, ErrUserTaken):
		return "linux_taken", ErrUserTaken.Error()
	case errors.Is(e, ErrUserGone):
		return "linux_gone", ErrUserGone.Error()
	case errors.Is(e, ErrUserCore):
		return "linux_core", ErrUserCore.Error()
	case errors.Is(e, ErrUserBusy):
		return "linux_busy", ErrUserBusy.Error()
	case errors.Is(e, ErrUserFail):
		return "linux_failed", ErrUserFail.Error()
	case errors.Is(e, ErrDatabaseName):
		return "database_name", ErrDatabaseName.Error()
	case errors.Is(e, ErrDatabaseTaken):
		return "database_taken", ErrDatabaseTaken.Error()
	case errors.Is(e, ErrDatabaseUser):
		return "database_user", ErrDatabaseUser.Error()
	case errors.Is(e, ErrDatabaseFail):
		return "database_failed", ErrDatabaseFail.Error()
	case errors.Is(e, ErrDatabaseCore):
		return "database_core", ErrDatabaseCore.Error()
	case errors.Is(e, ErrDatabaseGone):
		return "database_gone", ErrDatabaseGone.Error()
	case errors.Is(e, ErrDatabaseUsed):
		return "database_used", ErrDatabaseUsed.Error()
	case errors.Is(e, ErrDatabaseOwns):
		return "database_owns", ErrDatabaseOwns.Error()
	case errors.Is(e, ErrHomeStart):
		return "home_start", ErrHomeStart.Error()
	case errors.Is(e, ErrHomeBuild):
		return "home_build", ErrHomeBuild.Error()
	case errors.Is(e, ErrHomeData):
		return "home_data", ErrHomeData.Error()
	case errors.Is(e, ErrHomeStuck):
		return "home_stuck", ErrHomeStuck.Error()
	case errors.Is(e, ErrHomeGone):
		return "home_gone", ErrHomeGone.Error()
	case errors.Is(e, ErrHomeFactor):
		return "home_factor", ErrHomeFactor.Error()
	case errors.Is(e, ErrHomeRefused):
		return "home_refused", ErrHomeRefused.Error()
	case errors.Is(e, ErrMoveSame):
		return "move_same", ErrMoveSame.Error()
	case errors.Is(e, errMoveStart):
		return "move_start", errMoveStart.Error()
	case errors.Is(e, errMoveData):
		return "move_data", errMoveData.Error()
	case errors.Is(e, ErrTaskInvalid):
		return "task_invalid", ErrTaskInvalid.Error()
	case errors.Is(e, ErrTaskSchedule):
		return "task_schedule", ErrTaskSchedule.Error()
	case errors.Is(e, ErrTaskCron):
		return "task_cron", ErrTaskCron.Error()
	case errors.Is(e, ErrTaskDenied):
		return "task_denied", ErrTaskDenied.Error()
	case errors.Is(e, ErrTaskChanged):
		return "task_changed", ErrTaskChanged.Error()
	case errors.Is(e, ErrTaskMissing):
		return "task_missing", ErrTaskMissing.Error()
	case errors.Is(e, ErrTaskRunning):
		return "task_running", ErrTaskRunning.Error()
	case errors.Is(e, ErrFirewallRule):
		return "firewall_rule", ErrFirewallRule.Error()
	case errors.Is(e, ErrFirewallKind):
		return "firewall_kind", ErrFirewallKind.Error()
	case errors.Is(e, ErrFirewallSSH):
		return "firewall_ssh", ErrFirewallSSH.Error()
	case errors.Is(e, ErrFirewallGone):
		return "firewall_gone", ErrFirewallGone.Error()
	case errors.Is(e, ErrFirewallFail):
		return "firewall_failed", ErrFirewallFail.Error()
	case errors.Is(e, ErrCopySource):
		return "copy_source", ErrCopySource.Error()
	case errors.Is(e, ErrCopyShared):
		return "copy_shared", cleanReason(strings.TrimPrefix(e.Error(), ErrCopyShared.Error()+": "))
	case errors.Is(e, ErrCopyCompose):
		return "copy_compose", ErrCopyCompose.Error()
	case errors.Is(e, ErrCopyClone):
		return "copy_clone", ErrCopyClone.Error()
	case errors.Is(e, ErrVariables):
		return "invalid_variables", ErrVariables.Error()
	case errors.Is(e, ErrDatabase):
		return "database_silent", ErrDatabase.Error()
	case errors.Is(e, ErrDumpLogin):
		return "backup_login", ErrDumpLogin.Error()
	case errors.Is(e, ErrServiceCore):
		return "service_core", ErrServiceCore.Error()
	case errors.Is(e, ErrServiceMissing):
		return "service_missing", ErrServiceMissing.Error()
	case errors.Is(e, ErrServiceTool):
		return "service_tool", ErrServiceTool.Error()
	case errors.Is(e, ErrServiceSudo):
		return "service_sudo", ErrServiceSudo.Error()
	case errors.Is(e, ErrServiceAction):
		return "service_action", ErrServiceAction.Error()
	case errors.Is(e, ErrFolders):
		return "backup_folders", ErrFolders.Error()
	case errors.Is(e, ErrFolderGone):
		return "backup_folder_gone", ErrFolderGone.Error()
	case errors.Is(e, ErrCopyBroken):
		return "backup_broken", ErrCopyBroken.Error()
	case errors.Is(e, ErrRestoreHalf):
		return "restore_half", ErrRestoreHalf.Error()
	case errors.Is(e, ErrMustStop):
		return "restore_running", ErrMustStop.Error()
	case errors.Is(e, ErrInUse):
		return "resource_in_use", ErrInUse.Error()
	case errors.Is(e, ErrRunning):
		return "container_running", ErrRunning.Error()
	case errors.Is(e, ErrBuiltIn):
		return "network_builtin", ErrBuiltIn.Error()
	case errors.Is(e, ErrNameMismatch):
		return "name_confirmation_required", ErrNameMismatch.Error()
	case errors.Is(e, ErrResource):
		return "resource_gone", ErrResource.Error()
	case errors.Is(e, ErrGitKey):
		return "git_key", ErrGitKey.Error()
	case errors.Is(e, ErrGitRepo):
		return "git_repo", ErrGitRepo.Error()
	case errors.Is(e, ErrVersionMissing):
		return "version_missing", ErrVersionMissing.Error()
	case errors.Is(e, ErrVersionFiles):
		return "version_files", ErrVersionFiles.Error()
	case errors.Is(e, ErrFilePermission):
		return "file_permission", ErrFilePermission.Error()
	case errors.Is(e, ErrJoinFiles):
		return "join_files", ErrJoinFiles.Error()
	case errors.Is(e, ErrJoinTaken):
		return "join_taken", ErrJoinTaken.Error()
	case errors.Is(e, ErrJoinNames):
		return "join_names", ErrJoinNames.Error()
	case errors.Is(e, ErrJoinNetwork):
		return "join_network", ErrJoinNetwork.Error()
	case errors.Is(e, ErrSiteHost):
		return "site_host", ErrSiteHost.Error()
	case errors.Is(e, ErrSiteTaken):
		return "site_taken", ErrSiteTaken.Error()
	case errors.Is(e, ErrSiteMissing):
		return "site_missing", ErrSiteMissing.Error()
	case errors.Is(e, ErrSiteTarget):
		return "site_target", ErrSiteTarget.Error()
	case errors.Is(e, ErrSiteRedirect):
		return "site_redirect", ErrSiteRedirect.Error()
	case errors.Is(e, ErrSiteUsed):
		return "site_used", ErrSiteUsed.Error()
	case errors.Is(e, ErrSiteClosed):
		return "site_closed", ErrSiteClosed.Error()
	case errors.Is(e, ErrProxyReady):
		return "proxy_not_ready", ErrProxyReady.Error()
	case errors.Is(e, ErrProxyChanged):
		return "proxy_changed", ErrProxyChanged.Error()
	case errors.Is(e, ErrProxyRejected):
		return "proxy_rejected", strings.TrimPrefix(e.Error(), ErrProxyRejected.Error()+": ")
	case errors.Is(e, ErrImportName):
		return "import_name", ErrImportName.Error()
	case errors.Is(e, ErrUploadCompose):
		return "upload_compose", ErrUploadCompose.Error()
	case errors.Is(e, ErrUploadGone):
		return "upload_gone", ErrUploadGone.Error()
	case errors.Is(e, ErrImportExists):
		return "import_exists", ErrImportExists.Error()
	case errors.Is(e, ErrImportURL):
		return "import_url", ErrImportURL.Error()
	case errors.Is(e, ErrImportArchive):
		return "import_archive", ErrImportArchive.Error()
	case errors.Is(e, ErrImportLimit):
		return "import_limit", ErrImportLimit.Error()
	case errors.Is(e, ErrImportMissing):
		return "import_missing", ErrImportMissing.Error()
	case errors.Is(e, ErrComposeSource):
		return "compose_source", ErrComposeSource.Error()
	case errors.Is(e, ErrComposeMissing):
		return "compose_files_missing", ErrComposeMissing.Error()
	case errors.Is(e, ErrComposeTool):
		return "compose_unavailable", ErrComposeTool.Error()
	case errors.Is(e, ErrComposeOutput):
		return "compose_output", ErrComposeOutput.Error()
	case errors.As(e, &de):
		switch de.Status {
		case 403:
			return "docker_permission_denied", de.Error()
		case 404:
			return "docker_not_found", de.Error()
		case 409:
			return "docker_conflict", de.Error()
		}
		return "docker_rejected", de.Error()
	case errors.Is(e, ErrIdentity):
		return "ssh_identity_mismatch", "SSH host fingerprint mismatch"
	case errors.Is(e, ErrUnreachable):
		return "ssh_unreachable", ErrUnreachable.Error()
	case errors.Is(e, ErrAuth):
		return "ssh_auth_failed", ErrAuth.Error()
	case errors.Is(e, ErrTimeout), errors.Is(e, context.DeadlineExceeded):
		return "ssh_timeout", ErrTimeout.Error()
	case errors.Is(e, ErrConnect):
		return "ssh_handshake_failed", "SSH handshake failed"
	case errors.Is(e, ErrLinux):
		return "linux_required", ErrLinux.Error()
	case errors.Is(e, ErrDockerDenied):
		return "docker_permission_denied", ErrDockerDenied.Error()
	case errors.Is(e, ErrDocker):
		return "docker_unavailable", ErrDocker.Error()
	default:
		return "remote_failed", "Remote request failed; inspect before retrying"
	}
}
