package httptransport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

var statementDigits = strings.NewReplacer(
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
)

type statementExcelText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t statementExcelText) plain() string {
	var out strings.Builder
	out.WriteString(t.Text)
	for _, run := range t.Runs {
		out.WriteString(run.Text)
	}
	return out.String()
}

type statementExcelCell struct {
	Address string             `xml:"r,attr"`
	Kind    string             `xml:"t,attr"`
	Value   string             `xml:"v"`
	Formula *string            `xml:"f"`
	Text    statementExcelText `xml:"is"`
}

func (c statementExcelCell) plain(shared []statementExcelText) string {
	if c.Formula != nil {
		return ""
	}
	switch c.Kind {
	case "s":
		index, err := strconv.Atoi(c.Value)
		if err == nil && index >= 0 && index < len(shared) {
			return shared[index].plain()
		}
		return ""
	case "inlineStr":
		return c.Text.plain()
	default:
		return c.Value
	}
}

func parseZibalStatementXLSX(data []byte, provider string) ([]backoffice.FinanceStatementRowInput, int, error) {
	bad := errors.New("invalid_zibal_xlsx")
	workbook, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, 0, bad
	}
	const maxXMLBytes = 32 << 20
	var shared []statementExcelText
	if part, err := workbook.Open("xl/sharedStrings.xml"); err == nil {
		var stringsFile struct {
			Items []statementExcelText `xml:"si"`
		}
		err = xml.NewDecoder(io.LimitReader(part, maxXMLBytes)).Decode(&stringsFile)
		part.Close()
		if err != nil {
			return nil, 0, bad
		}
		shared = stringsFile.Items
	}
	sheet, err := workbook.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, 0, bad
	}
	defer sheet.Close()
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return nil, 0, err
	}
	columns := map[string]string{}
	var rows []backoffice.FinanceStatementRowInput
	skipped := 0
	decoder := xml.NewDecoder(io.LimitReader(sheet, maxXMLBytes))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, bad
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		var row struct {
			Cells []statementExcelCell `xml:"c"`
		}
		if decoder.DecodeElement(&row, &start) != nil {
			return nil, 0, bad
		}
		values := make(map[string]string, len(row.Cells))
		for _, cell := range row.Cells {
			column := strings.TrimRight(cell.Address, "0123456789")
			if value := strings.TrimSpace(cell.plain(shared)); column != "" && value != "" {
				values[column] = value
			}
		}
		if len(values) == 0 {
			continue
		}
		if len(columns) == 0 {
			for column, value := range values {
				columns[zibalColumnLabel(value)] = column
			}
			for _, name := range []string{"شماره تراکنش", "شماره سفارش", "مبلغ سفارش", "تاریخ پرداخت", "کد مرجع", "وضعیت"} {
				if columns[name] == "" {
					return nil, 0, errors.New("missing_zibal_column")
				}
			}
			continue
		}
		if len(rows)+skipped >= 20000 {
			return nil, 0, errors.New("statement_row_limit")
		}
		value := func(name string) string { return values[columns[name]] }
		if zibalColumnLabel(value("وضعیت")) != "موفق" {
			skipped++
			continue
		}
		rows = append(rows, backoffice.FinanceStatementRowInput{
			ExternalID: statementDigits.Replace(value("شماره تراکنش")), OrderReference: statementDigits.Replace(value("شماره سفارش")),
			EffectiveAt: parseZibalPaymentDate(value("تاریخ پرداخت"), location),
			Amount:      zibalAmount(value("مبلغ سفارش")), Reference: statementDigits.Replace(value("کد مرجع")),
			GatewayFee: zibalAmount(value("کارمزد")), NetworkFee: zibalAmount(value("کارمزد شبکه پرداخت")),
			Currency: "IRR", Direction: "in", GatewayID: provider,
		})
	}
	if len(columns) == 0 {
		return nil, 0, errors.New("missing_zibal_column")
	}
	return rows, skipped, nil
}

func zibalColumnLabel(value string) string {
	value = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200c", " ", "\u200f", "", "\ufeff", "").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func zibalAmount(value string) int64 {
	clean := strings.NewReplacer("٬", "", ",", "", " ", "").Replace(statementDigits.Replace(value))
	if clean == "" {
		return 0
	}
	amount, err := strconv.ParseInt(clean, 10, 64)
	if err != nil || amount < 0 {
		return -1
	}
	return amount
}

func parseZibalPaymentDate(value string, location *time.Location) time.Time {
	fields := strings.Fields(strings.ReplaceAll(statementDigits.Replace(value), "-", " "))
	if len(fields) != 2 {
		return time.Time{}
	}
	d := strings.Split(fields[0], "/")
	if len(d) != 3 {
		return time.Time{}
	}
	year, yErr := strconv.Atoi(d[0])
	month, mErr := strconv.Atoi(d[1])
	day, dErr := strconv.Atoi(d[2])
	clock, err := time.Parse("15:04:05", fields[1])
	if yErr != nil || mErr != nil || dErr != nil || err != nil {
		return time.Time{}
	}
	date, ok := backoffice.FinancePersianDate(year, month, day)
	if !ok {
		return time.Time{}
	}
	return time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, location)
}
