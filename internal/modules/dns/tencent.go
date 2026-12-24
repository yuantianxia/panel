// 腾讯云 DNSPod（官方 SDK：tencentcloud-sdk-go/tencentcloud/dnspod）。
package dns

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	dnspod "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/dnspod/v20210323"
)

type tencentProvider struct {
	c *dnspod.Client
}

func buildTencent(fields map[string]string) (Provider, error) {
	cred := common.NewCredential(fields["secret_id"], fields["secret_key"])
	cpf := profile.NewClientProfile()
	c, err := dnspod.NewClient(cred, "", cpf)
	if err != nil {
		return nil, fmt.Errorf("构造腾讯云客户端失败: %v", err)
	}
	return &tencentProvider{c: c}, nil
}

func sval(p *string) string {
	if p != nil {
		return *p
	}
	return ""
}

func u64val(p *uint64) uint64 {
	if p != nil {
		return *p
	}
	return 0
}

// noRecordErr DNSPod 查询记录为空时返回特定错误码，视为空列表。
func noRecordErr(err error) bool {
	if e, ok := err.(*errors.TencentCloudSDKError); ok {
		code := strings.ToUpper(e.Code)
		return strings.Contains(code, "NORECORD") ||
			strings.Contains(code, "NODATA") ||
			code == "RESOURCENOTFOUND.NORECORDOFDOMAIN" ||
			code == "RESOURCENOTFOUND.NODATAEXISTS"
	}
	return false
}

func (p *tencentProvider) ListZones() ([]Zone, error) {
	var out []Zone
	offset := int64(0)
	for {
		resp, err := p.c.DescribeDomainList(&dnspod.DescribeDomainListRequest{
			Offset: common.Int64Ptr(offset),
			Limit:  common.Int64Ptr(500),
		})
		if err != nil {
			return nil, fmt.Errorf("查询域名列表: %v", err)
		}
		if resp.Response == nil || len(resp.Response.DomainList) == 0 {
			break
		}
		for _, d := range resp.Response.DomainList {
			name := cleanName(sval(d.Name))
			if name != "" {
				out = append(out, Zone{ID: name, Name: name})
			}
		}
		offset += int64(len(resp.Response.DomainList))
		if len(resp.Response.DomainList) < 500 {
			break
		}
	}
	return out, nil
}

func (p *tencentProvider) ListRecords(zone string) ([]Record, error) {
	z := cleanName(zone)
	out := make([]Record, 0)
	var offset uint64
	for {
		resp, err := p.c.DescribeRecordList(&dnspod.DescribeRecordListRequest{
			Domain: common.StringPtr(z),
			Offset: common.Uint64Ptr(offset),
			Limit:  common.Uint64Ptr(3000),
		})
		if err != nil {
			if noRecordErr(err) {
				return out, nil
			}
			return nil, fmt.Errorf("查询解析记录: %v", err)
		}
		if resp.Response == nil || len(resp.Response.RecordList) == 0 {
			break
		}
		for _, r := range resp.Response.RecordList {
			sub := cleanName(sval(r.Name))
			name := fullName(sub, z)
			rtype := sval(r.Type)
			value := strings.TrimSpace(sval(r.Value))
			if rtype == "MX" {
				value = canonicalMX(value, int(u64val(r.MX)))
			}
			out = append(out, Record{
				ID:    strconv.FormatUint(u64val(r.RecordId), 10),
				Name:  name,
				Type:  rtype,
				Value: value,
				TTL:   int(u64val(r.TTL)),
				Line:  sval(r.Line),
			})
		}
		n := uint64(len(resp.Response.RecordList))
		offset += n
		if n < 3000 {
			break
		}
	}
	return out, nil
}

func (p *tencentProvider) CreateRecord(zone, sub, rtype, value string, ttl int) (string, error) {
	tr, err := translateOut("tencentcloud", rtype, value)
	if err != nil {
		return "", err
	}
	req := &dnspod.CreateRecordRequest{
		Domain:     common.StringPtr(cleanName(zone)),
		SubDomain:  common.StringPtr(cleanName(sub)),
		RecordType: common.StringPtr(tr.Type),
		RecordLine: common.StringPtr("默认"),
		Value:      common.StringPtr(tr.Value),
		TTL:        common.Uint64Ptr(uint64(ttl)),
	}
	if tr.Priority > 0 {
		req.MX = common.Uint64Ptr(uint64(tr.Priority))
	}
	resp, err := p.c.CreateRecord(req)
	if err != nil {
		return "", fmt.Errorf("创建解析记录: %v", err)
	}
	if resp.Response != nil {
		return strconv.FormatUint(u64val(resp.Response.RecordId), 10), nil
	}
	return "", nil
}

func (p *tencentProvider) UpdateRecord(zone, recordID, sub, rtype, value string, ttl int) error {
	rid, err := strconv.ParseUint(recordID, 10, 64)
	if err != nil {
		return fmt.Errorf("记录 ID 非法: %s", recordID)
	}
	tr, err := translateOut("tencentcloud", rtype, value)
	if err != nil {
		return err
	}
	req := &dnspod.ModifyRecordRequest{
		Domain:     common.StringPtr(cleanName(zone)),
		RecordId:   common.Uint64Ptr(rid),
		SubDomain:  common.StringPtr(cleanName(sub)),
		RecordType: common.StringPtr(tr.Type),
		RecordLine: common.StringPtr("默认"),
		Value:      common.StringPtr(tr.Value),
		TTL:        common.Uint64Ptr(uint64(ttl)),
	}
	if tr.Priority > 0 {
		req.MX = common.Uint64Ptr(uint64(tr.Priority))
	}
	_, err = p.c.ModifyRecord(req)
	if err != nil {
		return fmt.Errorf("更新解析记录: %v", err)
	}
	return nil
}

func (p *tencentProvider) DeleteRecord(zone, recordID string) error {
	rid, err := strconv.ParseUint(recordID, 10, 64)
	if err != nil {
		return fmt.Errorf("记录 ID 非法: %s", recordID)
	}
	_, err = p.c.DeleteRecord(&dnspod.DeleteRecordRequest{
		Domain:   common.StringPtr(cleanName(zone)),
		RecordId: common.Uint64Ptr(rid),
	})
	if err != nil {
		return fmt.Errorf("删除解析记录: %v", err)
	}
	return nil
}
