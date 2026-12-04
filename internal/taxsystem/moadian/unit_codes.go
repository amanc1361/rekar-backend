package moadian

import "github.com/google/uuid"

// resolveUnitCode prefers this item's mapping; old company defaults remain a fallback.
func resolveUnitCode(codes map[string]string, itemType string, itemID uuid.UUID, unit string) string {
	if code := codes[itemType+":"+itemID.String()+":"+unit]; code != "" {
		return code
	}
	return codes[unit]
}
