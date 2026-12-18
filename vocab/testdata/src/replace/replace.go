// Package replace is analyzed with the default scope and
// -words=tenant=,TableID=RelationID: only identifiers are read, as before.
// tenant is banned and TableID retired, and the messages say which.
package replace

// TableID's doc mentions tenant, and that is not read.
type TableID int // want `declares TableID, which contains the retired word "TableID": use RelationID`

var tenantName = "tenant" // want `declares tenantName, which contains the banned word "tenant": write it without that word$`

var _ TableID // want `uses TableID, which contains the retired word "TableID": use RelationID`
var _ = tenantName // want `uses tenantName, which contains the banned word "tenant": write it without that word$`
