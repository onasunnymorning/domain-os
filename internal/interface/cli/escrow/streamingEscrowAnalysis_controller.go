package escrow

import (
	"errors"
	"log"

	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// StreamingEscrowAnalysisController is an optimized controller for escrow analysis using single-pass streaming
type StreamingEscrowAnalysisController struct {
	svc *services.StreamingXMLEscrowService
}

// NewStreamingEscrowAnalysisController creates a new instance of StreamingEscrowAnalysisController
func NewStreamingEscrowAnalysisController(xmlFilename string) (*StreamingEscrowAnalysisController, error) {
	streamingService, err := services.NewStreamingXMLEscrowService(xmlFilename)
	if err != nil {
		return nil, err
	}

	return &StreamingEscrowAnalysisController{
		svc: streamingService,
	}, nil
}

// AnalyzeStreaming performs optimized single-pass analysis of the escrow file
func (c *StreamingEscrowAnalysisController) AnalyzeStreaming() error {
	// Perform single-pass streaming analysis
	if err := c.svc.StreamAnalyze(nil); err != nil {
		return err
	}

	// The parser logs a missing deposit or header tag and carries on, which
	// suits the import (its own checks follow). Here nothing follows, so a
	// file that is not a deposit has to fail the command.
	if c.svc.Deposit.ID == "" && c.svc.Deposit.Type == "" {
		return errors.New("no deposit tag found: the file is not an RDE deposit")
	}
	if c.svc.Header.TLD == "" && len(c.svc.Header.Count) == 0 {
		return errors.New("no header tag found: the deposit's object counts cannot be checked")
	}

	// Display results
	log.Printf("Analysis completed successfully!")
	log.Printf("📄 Deposit: %s", c.svc.GetDepositJSON())
	log.Printf("📊 Header: %s", c.svc.GetHeaderJSON())

	return nil
}

// GetBaseService returns the underlying XMLEscrowService for compatibility
func (c *StreamingEscrowAnalysisController) GetBaseService() *services.XMLEscrowService {
	return c.svc.XMLEscrowService
}
