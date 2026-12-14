// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"io"
	"strings"
)

// spdxFormatter writes the report as an SPDX 2.3 document, in tag-value
// form or as JSON. Both render the one spdxDocument built by
// newSpdxDocument, so the two formats cannot disagree.
type spdxFormatter struct {
	tagValue bool
	options  FormatOptions
}

// newSPDXFormatter returns the tag-value SPDX formatter.
func newSPDXFormatter(options FormatOptions) Formatter {
	return &spdxFormatter{tagValue: true, options: options}
}

// newSPDXJSONFormatter returns the JSON SPDX formatter.
func newSPDXJSONFormatter(options FormatOptions) Formatter {
	return &spdxFormatter{tagValue: false, options: options}
}

// Format builds the document for the report and writes it in the format
// this formatter was built for.
func (f *spdxFormatter) Format(w io.Writer, report Report) error {
	doc := newSpdxDocument(report, f.options)
	if f.tagValue {
		return writeSpdxTagValue(w, doc)
	}
	return writeSpdxJSON(w, doc)
}

// writeSpdxJSON writes the document as JSON, following the SPDX 2.3 JSON
// schema. HTML is not escaped, so free text keeps its characters.
func writeSpdxJSON(w io.Writer, doc *spdxDocument) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

// writeSpdxTagValue writes the document in tag-value form, as v1 did.
// Every field is one line, free text is wrapped in <text></text>, and
// names that came from untrusted disks hold no control characters, so
// no value can start a new line and forge a field.
func writeSpdxTagValue(w io.Writer, doc *spdxDocument) error {
	var b strings.Builder
	field := func(key, value string) {
		b.WriteString(key)
		b.WriteString(": ")
		b.WriteString(value)
		b.WriteByte('\n')
	}
	free := func(key, value string) {
		field(key, "<text>"+value+"</text>")
	}

	field("SPDXVersion", doc.SPDXVersion)
	field("DataLicense", doc.DataLicense)
	field("SPDXID", doc.SPDXID)
	field("DocumentName", doc.Name)
	field("DocumentNamespace", doc.Namespace)
	field("LicenseListVersion", doc.Creation.LicenseListVersion)
	field("Creator", doc.Creation.Creators[0])
	field("Created", doc.Creation.Created)
	if doc.Comment != "" {
		free("DocumentComment", doc.Comment)
	}

	for _, pkg := range doc.Packages {
		b.WriteByte('\n')
		field("PackageName", pkg.Name)
		field("SPDXID", pkg.SPDXID)
		field("PackageDownloadLocation", pkg.Download)
		field("FilesAnalyzed", boolTag(pkg.FilesAnalysed))
		if pkg.VerificationCode != nil {
			field("PackageVerificationCode", pkg.VerificationCode.Value)
		}
		field("PackageLicenseConcluded", pkg.LicenseConcluded)
		field("PackageLicenseDeclared", pkg.LicenseDeclared)
		for _, id := range pkg.LicenseInfoFromFiles {
			field("PackageLicenseInfoFromFiles", id)
		}
		field("PackageCopyrightText", pkg.CopyrightText)
		if pkg.Comment != "" {
			free("PackageComment", pkg.Comment)
		}
	}

	for _, f := range doc.Files {
		b.WriteByte('\n')
		field("FileName", f.FileName)
		field("SPDXID", f.SPDXID)
		for _, c := range f.Checksums {
			field("FileChecksum", c.Algorithm+": "+c.Value)
		}
		field("LicenseConcluded", f.LicenseConcluded)
		for _, id := range f.LicenseInfoInFiles {
			field("LicenseInfoInFile", id)
		}
		if f.LicenseComments != "" {
			free("LicenseComments", f.LicenseComments)
		}
		field("FileCopyrightText", f.CopyrightText)
	}

	for _, extracted := range doc.Extracted {
		b.WriteByte('\n')
		field("LicenseID", extracted.LicenseID)
		free("ExtractedText", extracted.ExtractedText)
		field("LicenseName", extracted.LicenseName)
	}

	if len(doc.Relations) > 0 {
		b.WriteByte('\n')
		for _, rel := range doc.Relations {
			field("Relationship", rel.Element+" "+rel.Type+" "+rel.Related)
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// boolTag renders a boolean as SPDX writes it.
func boolTag(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
