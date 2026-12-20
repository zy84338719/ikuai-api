package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	ikuaiapi "github.com/zy84338719/ikuai-api"
)

const sampleDiskJSON = `{
  "code": 0,
  "message": "Success",
  "results": {
    "data": [
      {
        "type": "dos",
        "disk": "nda",
        "system": 1,
        "block_size": 512,
        "creating": 0,
        "model": "Fanxiang S500Pro 512GB                  ",
        "size": 512110190592,
        "partition": [
          {
            "name": "nda3",
            "type": 0,
            "filesys": {"fs_uuid": "u3", "fs_type": "ext4"},
            "size": 52428800,
            "mounted": {"mt_purpose": "0", "mt_total": "45520896", "mt_name": "", "mt_used": "1772544", "mt_uses": "4", "mt_avail": "40078336"},
            "formating": 0
          },
          {
            "name": "nda4",
            "type": 1,
            "size": 10737418240
          },
          {
            "name": "nda5",
            "type": 2,
            "filesys": {"fs_uuid": "u5", "fs_type": "ext4"},
            "size": 10737418752,
            "mounted": {"mt_purpose": "0", "mt_total": "10464022528", "mt_name": "", "mt_used": "97644544", "mt_uses": "1", "mt_avail": "9812729856"},
            "formating": 0
          },
          {
            "name": "nda8",
            "type": 2,
            "filesys": {"fs_uuid": "u8", "fs_type": "ext4"},
            "size": 469047269888,
            "mounted": {"mt_purpose": "1", "mt_total": "460535721984", "mt_name": "disk", "mt_used": "353019805696", "mt_uses": "81", "mt_avail": "84046778368"},
            "formating": 0
          }
        ]
      }
    ]
  }
}`

func TestDiskServiceEndToEnd(t *testing.T) {
	var partPayload map[string]any
	var formatPart string
	var bindPayload map[string]any

	mockRouter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			FuncName string         `json:"func_name"`
			Action   string         `json:"action"`
			Param    map[string]any `json:"param"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.FuncName != "disk_mgmt" {
			_, _ = w.Write([]byte(`{"code":3001,"message":"wrong func"}`))
			return
		}
		switch req.Action {
		case "show":
			_, _ = w.Write([]byte(sampleDiskJSON))
		case "partition_disk":
			partPayload = req.Param
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "partition_format":
			formatPart, _ = req.Param["part"].(string)
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		case "partition_set":
			bindPayload = req.Param
			_, _ = w.Write([]byte(`{"code":0,"results":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"code":3001,"message":"unknown action"}`))
		}
	}))
	defer mockRouter.Close()

	ac, err := ikuaiapi.NewActionClient(mockRouter.URL, ikuaiapi.WithActionTokenFallback("tok"))
	if err != nil {
		t.Fatalf("NewActionClient: %v", err)
	}
	defer func() { _ = ac.Close(context.Background()) }()

	diskSvc := NewActionAPI(ac).Disk()
	ctx := context.Background()

	// 1. List parses disks, trims model, skips extended container type==1, protects nda3/nda5.
	res, err := diskSvc.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Summary.DiskCount != 1 || res.Summary.PartitionCount != 3 || res.Summary.Busy {
		t.Fatalf("unexpected summary: %+v", res.Summary)
	}
	if res.Disks[0].Model != "Fanxiang S500Pro 512GB" || !res.Disks[0].IsSystem {
		t.Fatalf("unexpected disk info: %+v", res.Disks[0])
	}
	if !res.Disks[0].Partitions[0].Protected || res.Disks[0].Partitions[0].Role != "system_config" {
		t.Fatalf("expected nda3 protected system_config: %+v", res.Disks[0].Partitions[0])
	}
	if !res.Disks[0].Partitions[1].Protected || res.Disks[0].Partitions[1].Role != "system_log" {
		t.Fatalf("expected nda5 protected system_log: %+v", res.Disks[0].Partitions[1])
	}
	if res.Disks[0].Partitions[2].Protected || res.Disks[0].Partitions[2].MountName != "disk" || res.Disks[0].Partitions[2].UsagePercent != 81 {
		t.Fatalf("unexpected nda8 partition: %+v", res.Disks[0].Partitions[2])
	}

	// 2. Partition validates limit (max 4 on system disk) and sets trailing part=0.
	if _, err := diskSvc.Partition(ctx, DiskPartitionRequest{Disk: "nda", SizesGB: []int{100, 100, 100, 100, 100}}); err == nil {
		t.Fatal("expected error when exceeding 4 partitions on system disk")
	}
	op, err := diskSvc.Partition(ctx, DiskPartitionRequest{Disk: "nda", SizesGB: []int{100, 200}})
	if err != nil {
		t.Fatalf("Partition: %v", err)
	}
	if !op.RequiresRestart {
		t.Fatal("expected RequiresRestart=true on system disk")
	}
	if partPayload["part1"] != float64(102400) || partPayload["part2"] != float64(0) {
		t.Fatalf("unexpected partition payload: %+v", partPayload)
	}

	// 3. Format reports RequiresRestart=true on system partition nda3.
	fop, err := diskSvc.Format(ctx, "nda3")
	if err != nil || !fop.RequiresRestart || formatPart != "nda3" {
		t.Fatalf("Format nda3: err=%v op=%+v part=%q", err, fop, formatPart)
	}

	// 4. Bind rejects protected system partition and validates mount_name rules.
	if _, err := diskSvc.Bind(ctx, DiskBindRequest{Part: "nda3", Purpose: DiskPurposeNormalStorage, MountName: "sys"}); err == nil {
		t.Fatal("expected protected partition nda3 bind to fail")
	}
	if _, err := diskSvc.Bind(ctx, DiskBindRequest{Part: "nda8", Purpose: DiskPurposeNormalStorage, MountName: "bad name!"}); err == nil {
		t.Fatal("expected invalid mount name to fail")
	}
	if _, err := diskSvc.Bind(ctx, DiskBindRequest{Part: "nda8", Purpose: DiskPurposeNormalStorage, MountName: "this_name_is_way_too_long"}); err == nil {
		t.Fatal("expected >16 byte mount name to fail")
	}
	if _, err := diskSvc.Bind(ctx, DiskBindRequest{Part: "nda8", Purpose: DiskPurposeDingTalkTransfer, MountName: "ignored"}); err != nil {
		t.Fatalf("Bind purpose 5: %v", err)
	}
	if bindPayload["mt_purpose"] != float64(5) || bindPayload["mt_name"] != "" {
		t.Fatalf("expected mt_name cleared when purpose!=1, got %+v", bindPayload)
	}
}

func TestFormatByteSize(t *testing.T) {
	if got := FormatByteSize(512110190592); got != "477 GB" {
		t.Fatalf("unexpected FormatByteSize: %q", got)
	}
	if got := DiskPurposeLabel(DiskPurposeBehaviorRecord); got != "行为记录" {
		t.Fatalf("unexpected label: %q", got)
	}
}
