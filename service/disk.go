package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

// iKuai 4.0 disk_mgmt partition business purpose codes (mt_purpose).
const (
	DiskPurposeNone             = 0 // 未分配 / purposeNone
	DiskPurposeNormalStorage    = 1 // 普通存储 / purposeNormalStorage
	DiskPurposeYouyuFanxing     = 2 // 有由放行 / purposeYouyuFanxing
	DiskPurposeVideoCache       = 3 // 视频缓存 / purposeVideoCache
	DiskPurposeBehaviorRecord   = 4 // 行为记录 / purposeBehaviorRecord
	DiskPurposeDingTalkTransfer = 5 // 钉钉传输 / purposeDingTalkTransfer
)

const (
	// DiskMaxSystemPartitions is the maximum partition count allowed on a system disk.
	DiskMaxSystemPartitions = 4
	// DiskMaxNormalPartitions is the maximum partition count allowed on a non-system disk.
	DiskMaxNormalPartitions = 8
	// DiskMaxMountNameBytes is the UTF-8 byte length ceiling enforced by iKuai 4.0 on mt_name.
	DiskMaxMountNameBytes = 16
)

var validMountNameRe = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_-]+$`)

// DiskService provides typed, standardized access to iKuai 4.0's native disk
// and partition management module (func_name="disk_mgmt") over root /Action/call.
type DiskService struct {
	caller ActionCaller
}

// NewDiskService builds a DiskService backed by any ActionCaller.
func NewDiskService(caller ActionCaller) *DiskService {
	return &DiskService{caller: caller}
}

// Disk returns the typed DiskService backed by the APIClient's web session.
func (a *APIClient) Disk() *DiskService {
	if a == nil || a.client == nil {
		return nil
	}
	return NewDiskService(a.client.ActionClient())
}

// Disk returns the typed DiskService sharing this ActionCaller.
func (a *ActionAPI) Disk() *DiskService {
	if a == nil {
		return nil
	}
	return NewDiskService(a.caller)
}

// DiskPurposeLabel maps an iKuai mt_purpose integer (0..5) to its canonical label.
func DiskPurposeLabel(purpose int) string {
	switch purpose {
	case DiskPurposeNone:
		return "未分配"
	case DiskPurposeNormalStorage:
		return "普通存储"
	case DiskPurposeYouyuFanxing:
		return "有由放行"
	case DiskPurposeVideoCache:
		return "视频缓存"
	case DiskPurposeBehaviorRecord:
		return "行为记录"
	case DiskPurposeDingTalkTransfer:
		return "钉钉传输"
	default:
		return fmt.Sprintf("业务#%d", purpose)
	}
}

// IsSystemProtectedPartition reports whether a partition is one of iKuai 4.0's
// built-in system partitions (part3 = system config, part5 = system log) that
// cannot be rebound to custom business purposes.
func IsSystemProtectedPartition(partName string, isSystemDisk bool) bool {
	if !isSystemDisk {
		return false
	}
	return strings.HasSuffix(partName, "3") || strings.HasSuffix(partName, "5")
}

// FormatByteSize renders a byte count in human-readable binary units (B..PB).
func FormatByteSize(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	val := float64(bytes) / float64(div)
	if val >= 100 || math.Abs(val-math.Round(val)) < 0.05 {
		return fmt.Sprintf("%.0f %s", val, units[exp])
	}
	return fmt.Sprintf("%.2f %s", val, units[exp])
}

// DiskPartition represents one primary or logical partition on an iKuai disk.
type DiskPartition struct {
	Name         string `json:"name"`
	Type         int    `json:"type"`           // 0=primary, 1=extended, 2=logical
	TypeLabel    string `json:"type_label"`     // 主分区 | 扩展分区 | 逻辑分区
	Role         string `json:"role,omitempty"` // system_config | system_log
	Protected    bool   `json:"protected"`
	Size         int64  `json:"size"`
	FSType       string `json:"fs_type,omitempty"`
	FSUUID       string `json:"fs_uuid,omitempty"`
	Mounted      bool   `json:"mounted"`
	MountName    string `json:"mount_name,omitempty"`
	Purpose      int    `json:"purpose"`
	PurposeLabel string `json:"purpose_label"`
	TotalBytes   int64  `json:"total_bytes"`
	UsedBytes    int64  `json:"used_bytes"`
	AvailBytes   int64  `json:"avail_bytes"`
	UsagePercent int    `json:"usage_percent"`
	Formatting   bool   `json:"formatting"`
}

// DiskInfo represents one physical disk reported by disk_mgmt.show.
type DiskInfo struct {
	Name        string          `json:"disk"`
	Model       string          `json:"model,omitempty"`
	Type        string          `json:"type,omitempty"` // dos | gpt
	BlockSize   int             `json:"block_size,omitempty"`
	Size        int64           `json:"size"`
	IsSystem    bool            `json:"is_system"`
	IsSSD       bool            `json:"is_ssd"`
	IsRemovable bool            `json:"is_removable"`
	IsBusy      bool            `json:"is_busy"`
	RAIDMember  string          `json:"raid_member,omitempty"`
	RAIDHolder  string          `json:"raid_holder,omitempty"`
	Partitions  []DiskPartition `json:"partitions"`
}

// DiskSummary aggregates capacity and state across all managed disks.
type DiskSummary struct {
	DiskCount      int   `json:"disk_count"`
	PartitionCount int   `json:"partition_count"`
	TotalCapacity  int64 `json:"total_capacity"`
	UsedSpace      int64 `json:"used_space"`
	AvailableSpace int64 `json:"available_space"`
	Busy           bool  `json:"busy"`
}

// DiskListResult is the standardized response of DiskService.List.
type DiskListResult struct {
	Summary DiskSummary    `json:"summary"`
	Disks   []DiskInfo     `json:"disks"`
	Raw     map[string]any `json:"raw,omitempty"`
}

// DiskPartitionRequest configures disk_mgmt.partition_disk.
// Provide either SizesGB (each partition in GB) or PartsMB (each partition in MB).
// The final partition size is always sent as 0 so iKuai allocates remaining disk space.
type DiskPartitionRequest struct {
	Disk    string `json:"disk"`
	SizesGB []int  `json:"sizes_gb,omitempty"`
	PartsMB []int  `json:"parts_mb,omitempty"`
}

// DiskFormatRequest configures disk_mgmt.partition_format.
type DiskFormatRequest struct {
	Part string `json:"part"`
}

// DiskBindRequest configures disk_mgmt.partition_set (business purpose & mount name).
type DiskBindRequest struct {
	Part      string `json:"part"`
	Purpose   int    `json:"mt_purpose"`
	MountName string `json:"mt_name,omitempty"`
}

// DiskOperationResult wraps the unwrapped result map from a mutating disk call.
type DiskOperationResult struct {
	Result          map[string]any `json:"result,omitempty"`
	RequiresRestart bool           `json:"requires_restart"`
}

// List queries all physical disks and partitions (disk_mgmt.show TYPE=data),
// filtering extended-partition container rows (type==1) and computing capacity KPIs.
func (s *DiskService) List(ctx context.Context) (*DiskListResult, error) {
	raw, err := callAction(ctx, s.caller, "disk_mgmt", "show", map[string]any{"TYPE": "data"})
	if err != nil {
		return nil, err
	}
	unwrapped := ikuaiapi.UnwrapActionResults(raw)
	list := ikuaiapi.ExtractActionList(raw, "data")

	disks := make([]DiskInfo, 0, len(list))
	var summary DiskSummary
	for _, d := range list {
		isSys := ikuaiapi.ActionInt(d, "system") == 1
		isSSD := ikuaiapi.ActionString(d, "rotational") == "0"
		isRem := ikuaiapi.ActionString(d, "removable") == "1"
		isBusy := ikuaiapi.ActionInt(d, "creating") == 1

		var rawParts []any
		if ps, ok := d["partition"].([]any); ok {
			rawParts = ps
		}
		parts := make([]DiskPartition, 0, len(rawParts))
		for _, rp := range rawParts {
			pm, ok := rp.(map[string]any)
			if !ok {
				continue
			}
			pType := ikuaiapi.ActionInt(pm, "type")
			if pType == 1 {
				// Extended partition container row is not a user mount point.
				continue
			}
			part := normalizePartition(pm, isSys, isBusy)
			if part.Mounted {
				summary.UsedSpace += part.UsedBytes
				summary.AvailableSpace += part.AvailBytes
			}
			if part.Formatting {
				summary.Busy = true
			}
			parts = append(parts, part)
			summary.PartitionCount++
		}

		if isBusy {
			summary.Busy = true
		}
		diskSize := actionInt64(d, "size")
		summary.TotalCapacity += diskSize

		disks = append(disks, DiskInfo{
			Name:        ikuaiapi.ActionString(d, "disk"),
			Model:       strings.TrimSpace(ikuaiapi.ActionString(d, "model")),
			Type:        ikuaiapi.ActionString(d, "type"),
			BlockSize:   ikuaiapi.ActionInt(d, "block_size"),
			Size:        diskSize,
			IsSystem:    isSys,
			IsSSD:       isSSD,
			IsRemovable: isRem,
			IsBusy:      isBusy,
			RAIDMember:  ikuaiapi.ActionString(d, "raid_member"),
			RAIDHolder:  ikuaiapi.ActionString(d, "raid_holdres"),
			Partitions:  parts,
		})
	}
	summary.DiskCount = len(disks)

	return &DiskListResult{
		Summary: summary,
		Disks:   disks,
		Raw:     unwrapped,
	}, nil
}

func normalizePartition(pm map[string]any, isSystemDisk, parentBusy bool) DiskPartition {
	name := ikuaiapi.ActionString(pm, "name")
	pType := ikuaiapi.ActionInt(pm, "type")
	typeLabel := "未知分区"
	switch pType {
	case 0:
		typeLabel = "主分区"
	case 2:
		typeLabel = "逻辑分区"
	}
	fsMap, _ := pm["filesys"].(map[string]any)
	fsType := ""
	fsUUID := ""
	if fsMap != nil {
		fsType = ikuaiapi.ActionString(fsMap, "fs_type")
		fsUUID = ikuaiapi.ActionString(fsMap, "fs_uuid")
	}
	mtMap, _ := pm["mounted"].(map[string]any)
	mounted := false
	mountName := ""
	purpose := DiskPurposeNormalStorage
	totalBytes, usedBytes, availBytes := int64(0), int64(0), int64(0)
	usagePct := 0
	if mtMap != nil && ikuaiapi.ActionString(mtMap, "mt_total") != "" {
		mounted = true
		mountName = ikuaiapi.ActionString(mtMap, "mt_name")
		purpose = ikuaiapi.ActionInt(mtMap, "mt_purpose")
		totalBytes = actionInt64(mtMap, "mt_total")
		usedBytes = actionInt64(mtMap, "mt_used")
		availBytes = actionInt64(mtMap, "mt_avail")
		usagePct = ikuaiapi.ActionInt(mtMap, "mt_uses")
	} else {
		purpose = DiskPurposeNone
	}

	protected := IsSystemProtectedPartition(name, isSystemDisk)
	role := ""
	purposeLabel := DiskPurposeLabel(purpose)
	if protected {
		if strings.HasSuffix(name, "3") {
			role = "system_config"
			purposeLabel = "系统配置"
		} else {
			role = "system_log"
			purposeLabel = "系统日志"
		}
	}

	return DiskPartition{
		Name:         name,
		Type:         pType,
		TypeLabel:    typeLabel,
		Role:         role,
		Protected:    protected,
		Size:         actionInt64(pm, "size"),
		FSType:       fsType,
		FSUUID:       fsUUID,
		Mounted:      mounted,
		MountName:    mountName,
		Purpose:      purpose,
		PurposeLabel: purposeLabel,
		TotalBytes:   totalBytes,
		UsedBytes:    usedBytes,
		AvailBytes:   availBytes,
		UsagePercent: usagePct,
		Formatting:   ikuaiapi.ActionInt(pm, "formating") == 1 || ikuaiapi.ActionInt(pm, "formatting") == 1 || parentBusy,
	}
}

// Partition partitions the specified physical disk via disk_mgmt.partition_disk.
// It validates partition count against iKuai's system (4) vs non-system (8) disk
// limits and sets the trailing partition size to 0 to claim remaining space.
func (s *DiskService) Partition(ctx context.Context, req DiskPartitionRequest) (*DiskOperationResult, error) {
	diskName := strings.TrimSpace(req.Disk)
	if diskName == "" {
		return nil, ikuaiapi.NewError("disk is required", ikuaiapi.WithCode(4900))
	}
	partsMB := make([]int, 0, len(req.PartsMB)+len(req.SizesGB))
	if len(req.PartsMB) > 0 {
		partsMB = append(partsMB, req.PartsMB...)
	} else {
		for _, gb := range req.SizesGB {
			partsMB = append(partsMB, gb*1024)
		}
	}
	if len(partsMB) == 0 {
		return nil, ikuaiapi.NewError("at least one partition size is required", ikuaiapi.WithCode(4900))
	}

	// Check disk metadata (system flag and total capacity) when not in dry-run.
	isSystem := false
	var diskSize int64
	if !s.isDryRun(ctx) {
		if listed, err := s.List(ctx); err == nil && listed != nil {
			for _, d := range listed.Disks {
				if d.Name == diskName {
					isSystem = d.IsSystem
					diskSize = d.Size
					break
				}
			}
		}
	}
	maxParts := DiskMaxNormalPartitions
	if isSystem {
		maxParts = DiskMaxSystemPartitions
	}
	if len(partsMB) > maxParts {
		return nil, ikuaiapi.NewError(
			fmt.Sprintf("disk %s supports at most %d partitions (requested %d)", diskName, maxParts, len(partsMB)),
			ikuaiapi.WithCode(4900),
		)
	}

	param := map[string]any{"disk": diskName}
	var sumMB int
	for i := 0; i < len(partsMB); i++ {
		size := partsMB[i]
		if i == len(partsMB)-1 {
			// iKuai 4.0 expects the trailing partition to be 0 (take remaining space).
			param[fmt.Sprintf("part%d", i+1)] = 0
			continue
		}
		if size <= 0 {
			return nil, ikuaiapi.NewError(
				fmt.Sprintf("part%d size must be positive", i+1),
				ikuaiapi.WithCode(4900),
			)
		}
		sumMB += size
		param[fmt.Sprintf("part%d", i+1)] = size
	}
	if diskSize > 0 && int64(sumMB)*1024*1024 > diskSize {
		return nil, ikuaiapi.NewError(
			fmt.Sprintf("sum of explicit partition sizes (%d MB) exceeds disk capacity (%s)", sumMB, FormatByteSize(diskSize)),
			ikuaiapi.WithCode(4900),
		)
	}

	raw, err := callAction(ctx, s.caller, "disk_mgmt", "partition_disk", param)
	if err != nil {
		return nil, err
	}
	return &DiskOperationResult{
		Result:          ikuaiapi.UnwrapActionResults(raw),
		RequiresRestart: isSystem,
	}, nil
}

// Format formats a partition via disk_mgmt.partition_format.
func (s *DiskService) Format(ctx context.Context, partName string) (*DiskOperationResult, error) {
	partName = strings.TrimSpace(partName)
	if partName == "" {
		return nil, ikuaiapi.NewError("part is required", ikuaiapi.WithCode(4900))
	}
	requiresRestart := s.isProtectedSystemPartition(ctx, partName)
	raw, err := callAction(ctx, s.caller, "disk_mgmt", "partition_format", map[string]any{"part": partName})
	if err != nil {
		return nil, err
	}
	return &DiskOperationResult{
		Result:          ikuaiapi.UnwrapActionResults(raw),
		RequiresRestart: requiresRestart,
	}, nil
}

// Bind updates a partition's business purpose and optional mount name via
// disk_mgmt.partition_set. System built-in partitions (part3/part5) are rejected.
func (s *DiskService) Bind(ctx context.Context, req DiskBindRequest) (*DiskOperationResult, error) {
	partName := strings.TrimSpace(req.Part)
	if partName == "" {
		return nil, ikuaiapi.NewError("part is required", ikuaiapi.WithCode(4900))
	}
	if req.Purpose < DiskPurposeNone || req.Purpose > DiskPurposeDingTalkTransfer {
		return nil, ikuaiapi.NewError("mt_purpose must be between 0 and 5", ikuaiapi.WithCode(4900))
	}
	if !s.isDryRun(ctx) && s.isProtectedSystemPartition(ctx, partName) {
		return nil, ikuaiapi.NewError(
			fmt.Sprintf("system partition %s cannot be rebound to a custom business purpose", partName),
			ikuaiapi.WithCode(4900),
		)
	}

	mountName := ""
	if req.Purpose == DiskPurposeNormalStorage {
		mountName = strings.TrimSpace(req.MountName)
		if mountName == "" {
			return nil, ikuaiapi.NewError("mt_name is required when mt_purpose is 1 (normal storage)", ikuaiapi.WithCode(4900))
		}
		if len(mountName) > DiskMaxMountNameBytes || !utf8.ValidString(mountName) {
			return nil, ikuaiapi.NewError(
				fmt.Sprintf("mt_name must be at most %d UTF-8 bytes", DiskMaxMountNameBytes),
				ikuaiapi.WithCode(4900),
			)
		}
		if !validMountNameRe.MatchString(mountName) {
			return nil, ikuaiapi.NewError("mt_name may only contain Chinese characters, letters, digits, '_' or '-'", ikuaiapi.WithCode(4900))
		}
	}

	raw, err := callAction(ctx, s.caller, "disk_mgmt", "partition_set", map[string]any{
		"part":       partName,
		"mt_name":    mountName,
		"mt_purpose": req.Purpose,
	})
	if err != nil {
		return nil, err
	}
	return &DiskOperationResult{
		Result:          ikuaiapi.UnwrapActionResults(raw),
		RequiresRestart: false,
	}, nil
}

func (s *DiskService) isDryRun(ctx context.Context) bool {
	raw, err := callAction(ctx, s.caller, "disk_mgmt", "show", map[string]any{"TYPE": "data"})
	return err == nil && isDryRunPayload(raw)
}

func (s *DiskService) isProtectedSystemPartition(ctx context.Context, partName string) bool {
	listed, err := s.List(ctx)
	if err != nil || listed == nil {
		return false
	}
	for _, d := range listed.Disks {
		for _, p := range d.Partitions {
			if p.Name == partName && p.Protected {
				return true
			}
		}
	}
	return false
}

func actionInt64(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch n := v.(type) {
		case int:
			return int64(n)
		case int64:
			return n
		case float64:
			return int64(n)
		case json.Number:
			if parsed, err := n.Int64(); err == nil {
				return parsed
			}
		case string:
			s := strings.TrimSpace(n)
			if s == "" {
				continue
			}
			var parsed int64
			if _, err := fmt.Sscanf(s, "%d", &parsed); err == nil {
				return parsed
			}
		}
	}
	return 0
}
