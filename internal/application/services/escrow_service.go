package services

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var (
	ErrDecodingToken = errors.New("error decoding token")
	ErrDecodingXML   = errors.New("error decoding XML")
)

// XMLEscrowService holds what an analysis of a deposit found (deposit and
// header tags, registrars, IDN table references, the analysis itself) and
// the checks that run over the extracted CSV files. It does not read the
// deposit: StreamingXMLEscrowService embeds it and fills it in one pass.
type XMLEscrowService struct {
	Deposit          entities.RDEDeposit             `json:"deposit"`
	Header           entities.RDEHeader              `json:"header"`
	Registrars       []entities.RDERegistrar         `json:"registrars"`
	IDNs             []entities.RDEIdnTableReference `json:"idns"`
	RegistrarMapping entities.RegistrarMapping       `json:"registrarMapping"`
	Analysis         entities.EscrowAnalysis         `json:"analysis"`
	uniqueContactIDs map[string]bool                 `json:"-"`
}

// NewXMLEscrowService returns the state for an analysis of the deposit in
// XMLFilename, failing if the file cannot be opened.
func NewXMLEscrowService(XMLFilename string) (*XMLEscrowService, error) {
	// Fail fast if we can't open the file
	f, err := os.Open(XMLFilename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	d := XMLEscrowService{}
	// Set filename and size
	d.Deposit.FileName = XMLFilename
	d.Deposit.FileSize = fi.Size()
	log.Printf("Escow file %s is %d MB\n", XMLFilename, d.Deposit.FileSize/1024/1024)

	// Initialize the registrar mapping
	d.RegistrarMapping = entities.NewRegistrarMapping()

	// Initialize the unique contact IDs map
	d.uniqueContactIDs = make(map[string]bool)

	return &d, nil
}

// GetDeposit returns the RdeDeposit element in JSON format
func (svc *XMLEscrowService) GetDepositJSON() string {
	jsonDepositBytes, err := json.MarshalIndent(svc.Deposit, "", "	")
	if err != nil {
		log.Fatal(err)
	}
	return string(jsonDepositBytes)
}

// GetHeader returns the RdeHeader element in JSON format
func (svc *XMLEscrowService) GetHeaderJSON() string {
	jsonHeaderBytes, err := json.MarshalIndent(svc.Header, "", "	")
	if err != nil {
		log.Fatal(err)
	}
	return string(jsonHeaderBytes)
}

// GetDepositFileNameWoExtension Returns the XML Deposit Filename without exitension
func (svc *XMLEscrowService) GetDepositFileNameWoExtension() string {
	return strings.Join(strings.Split(svc.Deposit.FileName, ".")[0:len(strings.Split(svc.Deposit.FileName, "."))-1], ".")
}

// getUniqueContactIDs streams through the contacts CSV row-by-row and
// collects column-0 (contact ID) into a set. Only the ID strings are
// retained — the full CSV rows are never held in memory.
func (svc *XMLEscrowService) getUniqueContactIDs() (map[string]bool, error) {
	contactIDs := make(map[string]bool)
	f, err := os.Open(svc.GetDepositFileNameWoExtension() + "-contacts.csv")
	if err != nil {
		return contactIDs, err
	}
	defer f.Close()
	r := csv.NewReader(f)

	// Skip header
	if _, err := r.Read(); err != nil {
		return contactIDs, err
	}

	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return contactIDs, err
		}
		if len(record) > 0 {
			contactIDs[record[0]] = true
		}
	}
	return contactIDs, nil
}

// LookForMissingContacts checks whether every contact ID referenced by
// domains (in -uniqueDomainContactIDs.csv) actually exists in the
// contacts file. Both CSVs are streamed row-by-row — no ReadAll().
func (svc *XMLEscrowService) LookForMissingContacts() error {
	var err error
	svc.uniqueContactIDs, err = svc.getUniqueContactIDs()
	if err != nil {
		return err
	}
	f, err := os.Open(svc.GetDepositFileNameWoExtension() + "-uniqueDomainContactIDs.csv")
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)

	// Skip header
	if _, err := r.Read(); err != nil {
		return err
	}

	errorCount := 0
	missingContactIDs := []string{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(record) > 0 && !svc.uniqueContactIDs[record[0]] {
			errorCount++
			missingContactIDs = append(missingContactIDs, record[0])
		}
	}
	if errorCount > 0 {
		svc.Analysis.MissingContacts = missingContactIDs
		log.Printf("🔥 ERROR Found %d missing contact IDs in %s \n", errorCount, svc.GetDepositFileNameWoExtension()+"-uniqueDomainContactIDs.csv")
	} else {
		log.Printf("✅ Found all domain contact IDs in the contact file\n")

	}
	return nil
}

// UnlinkedContactCheck Checks if the number of contacts is more than 4 times the number of domains. This could indicate unlinked contacts. This requires the header to be analyzed before use.
func (svc *XMLEscrowService) UnlinkedContactCheck() {
	if svc.Header.ContactCount() > svc.Header.DomainCount()*4 {
		log.Println("🔥 WARNING 🔥 Deposit contains more contacts than four times the number of domains, this could indicate the presence of unlinked contacts in the deposit")
	}
}

// Save Analysis to a JSON file
func (svc *XMLEscrowService) SaveAnalysis() error {
	bytes, err := json.MarshalIndent(svc, "", "	")
	if err != nil {
		return err
	}
	analysisFileName := svc.GetDepositFileNameWoExtension() + "-analysis.json"
	if err := os.WriteFile(analysisFileName, bytes, 0600); err != nil {
		return fmt.Errorf("saving analysis to %s: %w", analysisFileName, err)
	}
	log.Printf("✅  Saved analysis to: %s\n", analysisFileName)
	return nil
}
