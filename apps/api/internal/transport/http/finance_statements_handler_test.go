package httptransport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestFinanceStatementCSVAcceptsExcelBOMAndDateOnly(t *testing.T) {
	data := []byte("\ufeffdate,amount,reference,direction\r\n2026-12-14,9900000,TEST-BANK-1,in\r\n")
	rows, err := parseStatementCSV(data, "IRR")
	if err != nil || len(rows) != 1 || rows[0].Amount != 9900000 || rows[0].EffectiveAt.Format("2006-01-02T15:04:05Z07:00") != "2026-12-14T00:00:00+03:30" {
		t.Fatalf("CSV rows: %+v, %v", rows, err)
	}
}

func TestZibalStatementReadsOfficialColumnsAndPersianDate(t *testing.T) {
	var sheet strings.Builder
	sheet.WriteString("<worksheet><sheetData>")
	cells := [][]string{
		{"شماره تراکنش", "شماره سفارش", "مبلغ سفارش", "تاریخ پرداخت", "کد مرجع", "وضعیت", "کارمزد", "کارمزد شبکه پرداخت", "شماره کارت / شبا"},
		{"1234567890", "TEST-ORDER", "۵۵۰٬۰۰۰", "۱۴۰۵/۰۹/۲۹-۰۹:۲۱:۱۵", "000012345678", "موفق", "۲۰۰۰۰", "۳۰۰۰", "unneeded-data"},
		{"1234567891", "TEST-FAILED", "100", "", "", "ناموفق"},
	}
	for i, row := range cells {
		fmt.Fprintf(&sheet, `<row r="%d">`, i+1)
		for j, value := range row {
			fmt.Fprintf(&sheet, `<c r="%c%d" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+j, i+1, value)
		}
		sheet.WriteString("</row>")
	}
	sheet.WriteString("</sheetData></worksheet>")
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	part, err := writer.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(sheet.String())); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	rows, skipped, err := parseZibalStatementXLSX(data.Bytes(), "gateway-test")
	if err != nil || len(rows) != 1 || skipped != 1 {
		t.Fatalf("got %d rows, skipped %d, error %v", len(rows), skipped, err)
	}
	r := rows[0]
	if r.ExternalID != "1234567890" || r.OrderReference != "TEST-ORDER" || r.Reference != "000012345678" ||
		r.EffectiveAt.Format("2006-01-02T15:04:05Z07:00") != "2026-12-20T09:21:15+03:30" ||
		r.Currency != "IRR" || r.Amount != 550000 || r.GatewayFee != 20000 || r.NetworkFee != 3000 {
		t.Fatalf("unexpected normalized row: %+v", r)
	}
}
