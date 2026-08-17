package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ejina-gridops/internal/api"
	"ejina-gridops/internal/config"
	"ejina-gridops/internal/dispatch"
	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/service"
	"ejina-gridops/internal/store"
)

func main() {
	configPath := flag.String("config", "config.json", "path to configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	st := store.New(cfg.Store.Path)
	if err := st.Load(); err != nil {
		log.Printf("warning: load state: %v (starting fresh)", err)
	}

	parts := store.NewPartsInventory()
	disp := dispatch.New(st)
	svc := service.New(st, parts, disp, cfg)

	seedDemoData(svc, st)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go svc.Monitor().Run(ctx)

	router := api.NewRouter(svc)
	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("shutting down...")
		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("ejina-gridops listening on :%d", cfg.Server.Port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
	log.Println("server stopped")
}

type eqDef struct {
	id, name string
	typ      domain.EquipmentType
	cabin    string
	lat, lng float64
	// lastCal is the day the device's calibration was carried out, in
	// YYYY-MM-DD. The demo dates are month ends on purpose: that is where a
	// "one month later" schedule is easiest to get wrong.
	lastCal string
}

type teamDef struct {
	id, name string
	typ      domain.TeamType
	lat, lng float64
}

func seedDemoData(svc *service.Service, st *store.Store) {
	if len(st.ListEquipment()) > 0 {
		return
	}

	equipment := []eqDef{
		{"EQ-CAB-01", "1号储能电池舱", domain.EquipBatteryCabin, "CAB-01", 41.9547, 101.0675, "2026-01-31"},
		{"EQ-CAB-02", "2号储能电池舱", domain.EquipBatteryCabin, "CAB-02", 41.9550, 101.0680, "2026-03-31"},
		{"EQ-WS-01", "风光伏场站", domain.EquipWindSolarStation, "", 41.9500, 101.0600, "2026-05-30"},
		{"EQ-CONV-01", "构网型变流器", domain.EquipConverter, "", 41.9545, 101.0670, "2026-07-15"},
	}
	for _, e := range equipment {
		in := service.RegisterEquipmentInput{
			ID: e.id, Name: e.name, Type: e.typ, Lat: e.lat, Lng: e.lng, CabinNumber: e.cabin,
		}
		if e.lastCal != "" {
			if d, err := time.Parse("2006-01-02", e.lastCal); err == nil {
				in.LastCalibratedAt = &d
			}
		}
		_, _ = svc.RegisterEquipment(in)
	}

	teams := []teamDef{
		{"TEAM-INSP-01", "巡检一班", domain.TeamInspection, 41.9540, 101.0670},
		{"TEAM-INSP-02", "巡检二班", domain.TeamInspection, 41.9560, 101.0690},
		{"TEAM-REP-01", "抢修一班", domain.TeamRepair, 41.9530, 101.0660},
		{"TEAM-REP-02", "抢修二班", domain.TeamRepair, 41.9570, 101.0700},
	}
	for _, t := range teams {
		_, _ = svc.RegisterTeam(service.RegisterTeamInput{
			ID: t.id, Name: t.name, Type: t.typ, Lat: t.lat, Lng: t.lng,
		})
	}

	_ = svc.RegisterParts("CAB-01", "BCU_MODULE", 5)
	_ = svc.RegisterParts("CAB-01", "THERMAL_SENSOR", 10)
	_ = svc.RegisterParts("CAB-02", "BCU_MODULE", 5)
	_ = svc.RegisterParts("CAB-02", "COMM_MODULE", 8)

	log.Println("demo data seeded")
}
