package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// A small .xlsx writer for one sheet: text, numbers and formulas with their values, merged cells, and the handful of
// styles a quote needs. It writes the files a spreadsheet program reads; nothing else of the format is used.

// Cell styles, by index into cellXfs in xlsxStyles.
const (
	styleText      = 0 // plain text
	styleBold      = 1 // bold text
	styleTitle     = 2 // large bold text
	styleHead      = 3 // table header: bold, grey, bordered
	styleBox       = 4 // bordered text
	styleBoxNumber = 5 // bordered general number (quantities)
	styleBoxMoney  = 6 // bordered #,##0.## (amounts)
	styleBoldMoney = 7 // bordered bold #,##0.## (totals)
	styleCentre    = 8 // centred text
)

// xlsxCell is one cell: text, a number, or a formula with the value it shows until a program recalculates it.
type xlsxCell struct {
	Text    string
	Number  float64
	IsNum   bool
	Formula string
	Style   int
}

// xlsxRow is one row of cells; the first cell is column A.
type xlsxRow []xlsxCell

// xlsxSheet is a sheet with its rows, merged ranges and column widths (in characters).
type xlsxSheet struct {
	Name   string
	Rows   []xlsxRow
	Merges []string
	Widths []float64
}

func xlsxText(text string, style int) xlsxCell { return xlsxCell{Text: text, Style: style} }
func xlsxNum(v float64, style int) xlsxCell    { return xlsxCell{Number: v, IsNum: true, Style: style} }
func xlsxFormula(f string, v float64, style int) xlsxCell {
	return xlsxCell{Formula: f, Number: v, IsNum: true, Style: style}
}

// columnName is the letter(s) of a 0-based column index: 0 is A, 26 is AA.
func columnName(i int) string {
	name := ""
	for i >= 0 {
		name = string(rune('A'+i%26)) + name
		i = i/26 - 1
	}
	return name
}

// xmlText escapes s for an XML text node or attribute.
func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// writeXLSX writes the sheet as a complete .xlsx file.
func writeXLSX(sheet xlsxSheet) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := []struct{ name, body string }{
		{"[Content_Types].xml", xlsxContentTypes},
		{"_rels/.rels", xlsxRels},
		{"xl/workbook.xml", xlsxWorkbook(sheet.Name)},
		{"xl/_rels/workbook.xml.rels", xlsxWorkbookRels},
		{"xl/styles.xml", xlsxStyles},
		{"xl/worksheets/sheet1.xml", xlsxSheetXML(sheet)},
	}
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const xlsxXMLHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

const xlsxContentTypes = xlsxXMLHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
	`<Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
	`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
	`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
	`</Types>`

const xlsxRels = xlsxXMLHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

const xlsxWorkbookRels = xlsxXMLHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
	`</Relationships>`

func xlsxWorkbook(name string) string {
	return xlsxXMLHead + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="` + xmlText(name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
}

// xlsxStyles defines the fonts, fills, borders and the cell formats the styles above refer to, in that order.
const xlsxStyles = xlsxXMLHead + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="1"><numFmt numFmtId="164" formatCode="#,##0.##"/></numFmts>` +
	`<fonts count="3">` +
	`<font><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="14"/><name val="Calibri"/></font>` +
	`</fonts>` +
	`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFD9E1F2"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border><left style="thin"/><right style="thin"/><top style="thin"/><bottom style="thin"/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="9">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
	`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1" applyAlignment="1"><alignment horizontal="center"/></xf>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment vertical="center" wrapText="1"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`<xf numFmtId="164" fontId="1" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment horizontal="center"/></xf>` +
	`</cellXfs></styleSheet>`

func xlsxSheetXML(sheet xlsxSheet) string {
	var b strings.Builder
	b.WriteString(xlsxXMLHead)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"/></sheetViews>`)
	if len(sheet.Widths) > 0 {
		b.WriteString("<cols>")
		for i, w := range sheet.Widths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%s" customWidth="1"/>`, i+1, i+1, num(w))
		}
		b.WriteString("</cols>")
	}
	b.WriteString("<sheetData>")
	for ri, row := range sheet.Rows {
		fmt.Fprintf(&b, `<row r="%d">`, ri+1)
		for ci, c := range row {
			if c.Text == "" && !c.IsNum && c.Formula == "" && c.Style == styleText {
				continue
			}
			ref := fmt.Sprintf("%s%d", columnName(ci), ri+1)
			fmt.Fprintf(&b, `<c r="%s" s="%d"`, ref, c.Style)
			switch {
			case c.Formula != "":
				fmt.Fprintf(&b, `><f>%s</f><v>%s</v></c>`, xmlText(c.Formula), num(c.Number))
			case c.IsNum:
				fmt.Fprintf(&b, `><v>%s</v></c>`, num(c.Number))
			default:
				fmt.Fprintf(&b, ` t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, xmlText(c.Text))
			}
		}
		b.WriteString("</row>")
	}
	b.WriteString("</sheetData>")
	if len(sheet.Merges) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(sheet.Merges))
		for _, m := range sheet.Merges {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, m)
		}
		b.WriteString("</mergeCells>")
	}
	b.WriteString(`<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/>`)
	b.WriteString(`<pageSetup paperSize="9" orientation="portrait" fitToWidth="1" fitToHeight="0"/></worksheet>`)
	return b.String()
}

// num writes a number the way the file format reads it: plain decimal digits, no exponent.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
