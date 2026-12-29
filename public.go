package model

import "webtyp.com/fmt"

// PublicKind classifies an entity whose explicitly marked fields may appear on the public website and in schema.org
// JSON-LD. The zero value (PublicNone) keeps the entire table private — fail-closed by default.
type PublicKind uint8

const (
	PublicNone         PublicKind = iota // private: never exposed on the public site
	PublicOrganization                   // organization profile / brand identity (schema.org/Organization)
	PublicService                        // offered service or specialty (schema.org/Service)
	PublicPerson                         // practitioner or team member (schema.org/Person)
	PublicHours                          // weekly opening hours (schema.org/OpeningHoursSpecification)
	PublicHoliday                        // dated holiday or closure
	PublicArticle                        // published news or editorial post (schema.org/Article)
)

// PublicTiming says when a saved change of a public entity reaches the public website. The zero value waits until
// somebody publishes the site.
type PublicTiming uint8

const (
	PublishedOnRequest PublicTiming = iota // waits, with the other changes, for somebody to press Publish
	// PublishedOnSave is for facts a visitor acts on (opening hours, a closed day, a phone): the change goes out by
	// itself when whoever saved it may publish the site; otherwise it waits for the approval of somebody who may.
	PublishedOnSave
)

// PublicRole declares which slot of a public entity a field fills on the public website, Open Graph, JSON-LD and
// llms.txt. The zero value (PublicRoleNone) keeps the field private — internal business fields never leak.
type PublicRole uint8

const (
	PublicRoleNone      PublicRole = iota // private: never leaves the system
	PublicTitle                           // primary public name / heading
	PublicSummary                         // short public description or specialty
	PublicBody                            // full public text / article body
	PublicPrice                           // public price
	PublicCurrency                        // currency code for PublicPrice
	PublicImage                           // public photo or logo
	PublicPhone                           // public contact phone
	PublicEmail                           // public contact email
	PublicAddress                         // public street address
	PublicCity                            // city or town of PublicAddress, the word people add to a search
	PublicWebsite                         // public website URL
	PublicDate                            // public date (holiday, article publish date)
	PublicSchedule                        // public schedule / opening-hours window
	PublicShownWhenTrue                   // boolean visibility gate: row appears on the public site only while true
)

const (
	errPublicKindNoFields   = "model: PublicKind set but no field declares a PublicRole: "
	errPublicRoleNoKind     = "model: field declares PublicRole without Definition.PublicKind: "
	errPublicEncrypted      = "model: a field encrypted on device cannot declare a PublicRole: "
	errPublicGateMustBeBool = "model: PublicShownWhenTrue requires a boolean field: "
	errPublicOnSaveKind     = "model: PublishedOnSave is for the organization, its hours and its holidays: "
)

// ValidatePublic checks that public visibility declarations are consistent:
//   - a Definition with PublicKind != PublicNone must mark at least one field with PublicRole != PublicRoleNone;
//   - a field with PublicRole != PublicRoleNone requires its Definition to declare a PublicKind;
//   - a field marked EncryptedOnDevice can never declare a PublicRole;
//   - PublicShownWhenTrue is valid only on a boolean field (FieldBool);
//   - PublishedOnSave is valid only for facts: PublicOrganization, PublicHours and PublicHoliday.
func ValidatePublic(def Definition) error {
	hasPublicField := false
	for _, f := range def.Fields {
		if f.PublicRole != PublicRoleNone {
			if def.PublicKind == PublicNone {
				return fmt.Err(errPublicRoleNoKind + def.Name + "." + f.Name)
			}
			if f.IsEncryptedOnDevice() {
				return fmt.Err(errPublicEncrypted + def.Name + "." + f.Name)
			}
			if f.PublicRole == PublicShownWhenTrue && (f.Type == nil || f.Type.Storage() != FieldBool) {
				return fmt.Err(errPublicGateMustBeBool + def.Name + "." + f.Name)
			}
			if f.PublicRole != PublicShownWhenTrue {
				hasPublicField = true
			}
		}
	}
	if def.PublicKind != PublicNone && !hasPublicField {
		return fmt.Err(errPublicKindNoFields + def.Name)
	}
	if def.PublicTiming == PublishedOnSave {
		switch def.PublicKind {
		case PublicOrganization, PublicHours, PublicHoliday:
		default:
			return fmt.Err(errPublicOnSaveKind + def.Name)
		}
	}
	return nil
}
