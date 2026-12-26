package main

import (
	"fmt"
	"os"
	"time"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/repository/prusaini"
)

func main() {
	t := time.Now()
	b, err := prusaini.New().Read(os.Args[1], domain.Scope{FilamentVendors: []string{"Generic", "Prusa Polymers", "Made for Prusa"}, ExcludePrinterModels: []string{"MK2.5S", "MK2.5", "MK2.5SMMU2S", "MK2.5MMU2", "MK2S", "MK2SMM"}})
	fmt.Println(err, b.Version, len(b.Models), len(b.Printers), len(b.Prints), len(b.Filaments), time.Since(t))
}
