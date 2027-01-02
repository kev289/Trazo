// Package invoices reads the electronic invoices of suppliers (DIAN, UBL 2.1)
// and turns their lines into stock entries with their cost and VAT.
//
// In Colombia a supplier's invoice arrives by mail as a .zip with a PDF and an
// XML. The XML is usually an AttachedDocument whose Description carries the
// Invoice itself as text (CDATA); sometimes the Invoice comes alone. Both are
// read here. Everything Trazo needs is in the Invoice: the supplier's NIT and
// name, the number, the CUFE (the DIAN's unique code, so the same invoice is
// never entered twice), the date, the totals, and every line with its
// quantity, price, VAT and the supplier's product codes.
//
// encoding/xml never fetches external entities, so a hostile XML cannot make
// the server read files or call other hosts. The zip is read with limits, so
// a "zip bomb" cannot fill the memory.
package invoices

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	MaxFileSize      = 5 << 20  // what the upload takes
	maxUnzippedEntry = 10 << 20 // the largest XML read out of a zip
	maxZipEntries    = 20
	maxLines         = 1000
)

var (
	ErrUnsupportedFile = errors.New("the file must be the invoice's .zip or .xml")
	ErrNotAnInvoice    = errors.New("the file has no electronic invoice")
	ErrUnreadable      = errors.New("the invoice could not be read")
)

// Parsed is an invoice as Trazo keeps it.
type Parsed struct {
	Number       string
	CUFE         string
	IssueDate    *time.Time
	Currency     string
	SupplierNIT  string
	SupplierName string
	BuyerNIT     string
	Subtotal     float64 // before taxes
	TaxTotal     float64 // VAT and the other taxes of the invoice
	Total        float64 // what is paid
	Lines        []ParsedLine
}

type ParsedLine struct {
	Number       int
	Description  string
	SellerCode   string // the supplier's own code
	StandardCode string // usually the GTIN/EAN barcode
	Quantity     float64
	UnitCode     string // UN/ECE code: 94 = unit, KGM = kilogram…
	UnitPrice    float64
	LineTotal    float64 // before taxes
	TaxAmount    float64
	TaxPercent   float64
}

// The XML structures, read by local name so the namespaces (cbc:, cac:)
// do not matter.
type attachedDocument struct {
	XMLName    xml.Name `xml:"AttachedDocument"`
	Attachment struct {
		Description string `xml:"ExternalReference>Description"`
	} `xml:"Attachment"`
}

type amount struct {
	Value string `xml:",chardata"`
}

type party struct {
	TaxSchemes []struct {
		RegistrationName string `xml:"RegistrationName"`
		CompanyID        string `xml:"CompanyID"`
	} `xml:"Party>PartyTaxScheme"`
	LegalEntity []struct {
		RegistrationName string `xml:"RegistrationName"`
		CompanyID        string `xml:"CompanyID"`
	} `xml:"Party>PartyLegalEntity"`
	Names []string `xml:"Party>PartyName>Name"`
}

type taxTotal struct {
	TaxAmount amount `xml:"TaxAmount"`
	Subtotals []struct {
		Percent string `xml:"TaxCategory>Percent"`
		Scheme  string `xml:"TaxCategory>TaxScheme>ID"`
	} `xml:"TaxSubtotal"`
}

type invoiceLine struct {
	ID       string `xml:"ID"`
	Quantity struct {
		Value    string `xml:",chardata"`
		UnitCode string `xml:"unitCode,attr"`
	} `xml:"InvoicedQuantity"`
	LineExtension amount     `xml:"LineExtensionAmount"`
	TaxTotals     []taxTotal `xml:"TaxTotal"`
	Item          struct {
		Description  []string `xml:"Description"`
		SellerCode   string   `xml:"SellersItemIdentification>ID"`
		StandardCode string   `xml:"StandardItemIdentification>ID"`
	} `xml:"Item"`
	Price struct {
		Amount       amount `xml:"PriceAmount"`
		BaseQuantity amount `xml:"BaseQuantity"`
	} `xml:"Price"`
}

type invoice struct {
	XMLName   xml.Name   `xml:"Invoice"`
	ID        string     `xml:"ID"`
	UUID      string     `xml:"UUID"`
	IssueDate string     `xml:"IssueDate"`
	Currency  string     `xml:"DocumentCurrencyCode"`
	Supplier  party      `xml:"AccountingSupplierParty"`
	Customer  party      `xml:"AccountingCustomerParty"`
	TaxTotals []taxTotal `xml:"TaxTotal"`
	Totals    struct {
		LineExtension amount `xml:"LineExtensionAmount"`
		TaxExclusive  amount `xml:"TaxExclusiveAmount"`
		TaxInclusive  amount `xml:"TaxInclusiveAmount"`
		Payable       amount `xml:"PayableAmount"`
	} `xml:"LegalMonetaryTotal"`
	Lines []invoiceLine `xml:"InvoiceLine"`
}

// Parse reads a .zip or an .xml and returns the invoice inside.
func Parse(name string, data []byte) (Parsed, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".xml":
		return parseXML(data)
	case ".zip":
		return parseZip(data)
	}
	return Parsed{}, ErrUnsupportedFile
}

func parseZip(data []byte) (Parsed, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Parsed{}, ErrUnreadable
	}
	if len(r.File) > maxZipEntries {
		return Parsed{}, ErrUnreadable
	}
	for _, f := range r.File {
		if strings.ToLower(path.Ext(f.Name)) != ".xml" || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(rc, maxUnzippedEntry+1))
		rc.Close()
		if err != nil || len(body) > maxUnzippedEntry {
			return Parsed{}, ErrUnreadable
		}
		if p, err := parseXML(body); err == nil {
			return p, nil
		}
	}
	return Parsed{}, ErrNotAnInvoice
}

func parseXML(data []byte) (Parsed, error) {
	root, err := rootName(data)
	if err != nil {
		return Parsed{}, ErrUnreadable
	}
	switch root {
	case "AttachedDocument":
		var doc attachedDocument
		if err := xml.Unmarshal(data, &doc); err != nil {
			return Parsed{}, ErrUnreadable
		}
		inner := strings.TrimSpace(doc.Attachment.Description)
		if inner == "" {
			return Parsed{}, ErrNotAnInvoice
		}
		if r, err := rootName([]byte(inner)); err != nil || r != "Invoice" {
			return Parsed{}, ErrNotAnInvoice
		}
		return parseInvoice([]byte(inner))
	case "Invoice":
		return parseInvoice(data)
	}
	return Parsed{}, ErrNotAnInvoice
}

// rootName is the local name of the first element.
func rootName(data []byte) (string, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se.Name.Local, nil
		}
	}
}

func parseInvoice(data []byte) (Parsed, error) {
	var inv invoice
	if err := xml.Unmarshal(data, &inv); err != nil {
		return Parsed{}, ErrUnreadable
	}
	if len(inv.Lines) > maxLines {
		return Parsed{}, ErrUnreadable
	}
	p := Parsed{
		Number:       strings.TrimSpace(inv.ID),
		CUFE:         strings.TrimSpace(inv.UUID),
		Currency:     strings.TrimSpace(inv.Currency),
		SupplierNIT:  nit(inv.Supplier),
		SupplierName: partyName(inv.Supplier),
		BuyerNIT:     nit(inv.Customer),
		Subtotal:     num(inv.Totals.LineExtension),
		Total:        num(inv.Totals.Payable),
	}
	if p.Total == 0 {
		p.Total = num(inv.Totals.TaxInclusive)
	}
	for _, t := range inv.TaxTotals {
		p.TaxTotal += num(t.TaxAmount)
	}
	if d, err := time.Parse("2006-01-02", strings.TrimSpace(inv.IssueDate)); err == nil {
		p.IssueDate = &d
	}
	if p.Number == "" || p.CUFE == "" || p.SupplierNIT == "" {
		return Parsed{}, ErrNotAnInvoice
	}
	for i, l := range inv.Lines {
		line := ParsedLine{
			Number:       i + 1,
			Description:  strings.TrimSpace(strings.Join(l.Item.Description, " ")),
			SellerCode:   strings.TrimSpace(l.Item.SellerCode),
			StandardCode: strings.TrimSpace(l.Item.StandardCode),
			Quantity:     num(l.Quantity.Value),
			UnitCode:     strings.TrimSpace(l.Quantity.UnitCode),
			LineTotal:    num(l.LineExtension),
		}
		if n, err := strconv.Atoi(strings.TrimSpace(l.ID)); err == nil {
			line.Number = n
		}
		price := num(l.Price.Amount)
		if base := num(l.Price.BaseQuantity); base > 0 {
			price /= base
		}
		line.UnitPrice = price
		if line.UnitPrice == 0 && line.Quantity > 0 {
			line.UnitPrice = line.LineTotal / line.Quantity
		}
		for _, t := range l.TaxTotals {
			line.TaxAmount += num(t.TaxAmount)
			for _, s := range t.Subtotals {
				// 01 is VAT (IVA) in the DIAN's tax table.
				if strings.TrimSpace(s.Scheme) == "01" {
					line.TaxPercent = num(s.Percent)
				}
			}
		}
		p.Lines = append(p.Lines, line)
	}
	return p, nil
}

func num(v any) float64 {
	var s string
	switch v := v.(type) {
	case amount:
		s = v.Value
	case string:
		s = v
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return f
}

// nit is the party's tax id, without the check digit (which DIAN's XML puts
// in an attribute, not in the text).
func nit(p party) string {
	for _, t := range p.TaxSchemes {
		if id := strings.TrimSpace(t.CompanyID); id != "" {
			return id
		}
	}
	for _, l := range p.LegalEntity {
		if id := strings.TrimSpace(l.CompanyID); id != "" {
			return id
		}
	}
	return ""
}

func partyName(p party) string {
	for _, t := range p.TaxSchemes {
		if n := strings.TrimSpace(t.RegistrationName); n != "" {
			return n
		}
	}
	for _, l := range p.LegalEntity {
		if n := strings.TrimSpace(l.RegistrationName); n != "" {
			return n
		}
	}
	for _, n := range p.Names {
		if n = strings.TrimSpace(n); n != "" {
			return n
		}
	}
	return ""
}
