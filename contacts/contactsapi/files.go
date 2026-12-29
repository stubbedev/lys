package contactsapi

import "context"

// Imported is how many contacts a file brought, and what takes them away again.
type Imported struct {
	Contacts int64
	Undo     Token
}

// Import adds the contacts of a .vcf file to an address book, the usual one for
// "". One that is there already becomes as the file has it.
func (c Client) Import(ctx context.Context, to BookID, file []byte) (Imported, error) {
	return ask[Imported](ctx, c, "import contacts", "Import", to, file)
}

// Export are the cards of people as a .vcf file, all of them for no ids.
func (c Client) Export(ctx context.Context, ids []CardID) ([]byte, error) {
	return ask[[]byte](ctx, c, "export contacts", "Export", ids)
}

// ExportBook is an address book as a .vcf file.
func (c Client) ExportBook(ctx context.Context, id BookID) ([]byte, error) {
	return ask[[]byte](ctx, c, "export an address book", "ExportBook", id)
}

// Read are the contacts of a .vcf file, which adds none.
func (c Client) Read(ctx context.Context, file []byte) ([]Contact, error) {
	return ask[[]Contact](ctx, c, "read contacts", "Read", file)
}
