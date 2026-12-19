package snmpx

import (
	"context"
	"math"
	"testing"

	"hoptrace/internal/biz"
)

type fakeOpticalSess struct {
	walk map[string][]PDU
	get  map[string]PDU
}

func (f *fakeOpticalSess) Get(_ context.Context, oids []string) ([]PDU, error) {
	out := make([]PDU, 0, len(oids))
	for _, oid := range oids {
		if p, ok := f.get[oid]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeOpticalSess) Walk(_ context.Context, oid string) ([]PDU, error) {
	return f.walk[oid], nil
}

func (f *fakeOpticalSess) Close() error { return nil }

func TestHuaweiOpticalDOM_RealS9306Calibration(t *testing.T) {
	// 来自 9306 (192.168.140.100) 真机实测的 hwOpticalModuleInfoTable 数据
	sess := &fakeOpticalSess{
		walk: map[string][]PDU{
			oidHwOptRxDbm: {
				{OID: oidHwOptRxDbm + ".67485710", Value: int64(0)},    // 无光
				{OID: oidHwOptRxDbm + ".67485838", Value: int64(-1)},   // 无模块/无效
				{OID: oidHwOptRxDbm + ".67750030", Value: int64(346)},  // 346 uW ≈ -4.61 dBm
				{OID: oidHwOptRxDbm + ".67750158", Value: int64(326)},  // 326 uW ≈ -4.87 dBm
				{OID: oidHwOptRxDbm + ".67750999", Value: int64(2)},    // 2 uW ≈ -26.99 dBm (光衰异常)
			},
		},
		get: map[string]PDU{
			"1.3.6.1.2.1.47.1.1.1.1.7.67750030": {OID: "1.3.6.1.2.1.47.1.1.1.1.7.67750030", Value: "XGigabitEthernet2/0/34"},
			"1.3.6.1.2.1.47.1.1.1.1.7.67750158": {OID: "1.3.6.1.2.1.47.1.1.1.1.7.67750158", Value: "XGigabitEthernet2/0/36"},
			"1.3.6.1.2.1.47.1.1.1.1.7.67750999": {OID: "1.3.6.1.2.1.47.1.1.1.1.7.67750999", Value: "XGigabitEthernet6/0/0"},
			oidHwOptTxDbm + ".67750030":         {OID: oidHwOptTxDbm + ".67750030", Value: int64(345)},
			oidHwOptTemp + ".67750030":          {OID: oidHwOptTemp + ".67750030", Value: int64(31)},
			oidHwOptBias + ".67750030":          {OID: oidHwOptBias + ".67750030", Value: int64(7476)},
			oidHwOptSerial + ".67750030":        {OID: oidHwOptSerial + ".67750030", Value: "PQH429J         "},
			oidHwOptTemp + ".67750999":          {OID: oidHwOptTemp + ".67750999", Value: int64(-255)}, // 无效温度哨兵
		},
	}

	ifs := []*biz.Interface{
		{IfIndex: 152, Name: "XGigabitEthernet2/0/34", OperStatus: "up"},
		{IfIndex: 154, Name: "XGigabitEthernet2/0/36", OperStatus: "up"},
		{IfIndex: 77, Name: "XGigabitEthernet6/0/0", OperStatus: "up"},
	}

	readOpticalDOM(context.Background(), sess, huaweiDriver{}, ifs)

	if !ifs[0].OpticalPresent {
		t.Fatal("expected XGigabitEthernet2/0/34 to match via entPhysicalName")
	}
	if math.Abs(ifs[0].OpticalRxDbm-(-4.61)) > 0.02 {
		t.Fatalf("RxDbm got %.2f, want -4.61", ifs[0].OpticalRxDbm)
	}
	if math.Abs(ifs[0].OpticalTxDbm-(-4.62)) > 0.02 {
		t.Fatalf("TxDbm got %.2f, want -4.62", ifs[0].OpticalTxDbm)
	}
	if ifs[0].OpticalTempC != 31 {
		t.Fatalf("TempC got %.1f, want 31", ifs[0].OpticalTempC)
	}
	if math.Abs(ifs[0].OpticalBiasMa-7.5) > 0.1 {
		t.Fatalf("BiasMa got %.2f, want ~7.5", ifs[0].OpticalBiasMa)
	}
	if ifs[0].OpticalSerial != "PQH429J" {
		t.Fatalf("Serial got %q, want PQH429J", ifs[0].OpticalSerial)
	}

	if !ifs[2].OpticalPresent || ifs[2].OpticalRxDbm > -25 {
		t.Fatalf("expected low optical power on port 6/0/0, got present=%v rx=%.2f", ifs[2].OpticalPresent, ifs[2].OpticalRxDbm)
	}
	if ifs[2].OpticalTempC != 0 {
		t.Fatalf("expected sentinel temp -255 ignored, got %.1f", ifs[2].OpticalTempC)
	}
}
