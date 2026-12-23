package sub

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/fatedier/frp/pkg/config"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/config/v1/validation"
	"github.com/fatedier/frp/pkg/policy/security"
	"github.com/fatedier/frp/pkg/util/log"
	"github.com/fatedier/frp/pkg/util/version"

	tclient "github.com/CoiiChan/frpc-txtdomain/internal/client"
)

var (
	cfgFile          string
	showVersion      bool
	strictConfigMode bool
	allowUnsafe      []string

	// TXT-domain options.
	txtDomain         string
	txtDomainInterval time.Duration
	txtDomainProtocol bool
)

func init() {
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "./frpc.toml", "config file of frpc")
	rootCmd.PersistentFlags().BoolVarP(&showVersion, "version", "v", false, "version of frpc-txtdomain")
	rootCmd.PersistentFlags().BoolVarP(&strictConfigMode, "strict_config", "", true, "strict config parsing mode, unknown fields will cause an error")

	rootCmd.PersistentFlags().StringSliceVarP(&allowUnsafe, "allow-unsafe", "", []string{},
		fmt.Sprintf("allowed unsafe features, one or more of: %s", joinStrings(security.ClientUnsafeFeatures)))

	rootCmd.PersistentFlags().StringVar(&txtDomain, "txt-domain", "",
		"fixed domain whose TXT record holds the frps endpoint (e.g. frps.example.com)")
	rootCmd.PersistentFlags().DurationVar(&txtDomainInterval, "txt-domain-interval", 60*time.Second,
		"how often to re-read the TXT record while connected")
	rootCmd.PersistentFlags().BoolVar(&txtDomainProtocol, "txt-domain-protocol", false,
		"also override transport.protocol from the TXT record scheme (tcp://, ws://, ...)")
}

func joinStrings(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

var rootCmd = &cobra.Command{
	Use:   "frpc-txtdomain",
	Short: "frpc-txtdomain is an frpc that resolves its server endpoint from a domain's TXT record",
	Long: `frpc-txtdomain is a drop-in frpc client that stays compatible with the official frps.
Instead of using a static serverAddr/serverPort, it reads the current frps endpoint
from the TXT record of a fixed domain name. This lets the client follow a changing
public IP:port (e.g. published by a STUN + DDNS agent) without editing the config.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if showVersion {
			fmt.Println(VersionString(version.Full()))
			return nil
		}
		err := runClient(cfgFile)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return nil
	},
}

// Execute runs the root command.
func Execute() {
	rootCmd.SetGlobalNormalizationFunc(config.WordSepNormalizeFunc)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func handleTermSignal(svr *tclient.Service) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	svr.GracefulClose(500 * time.Millisecond)
}

func runClient(cfgFilePath string) error {
	result, err := config.LoadClientConfigResult(cfgFilePath, strictConfigMode)
	if err != nil {
		return err
	}
	if result.IsLegacyFormat {
		fmt.Printf("WARNING: ini format is deprecated and the support will be removed in the future, " +
			"please use yaml/json/toml format instead!\n")
	}
	return runClientWithAggregator(result, cfgFilePath)
}

func runClientWithAggregator(result *config.ClientConfigLoadResult, cfgFilePath string) error {
	configSource := source.NewConfigSource()
	if err := configSource.ReplaceAll(result.Proxies, result.Visitors); err != nil {
		return fmt.Errorf("failed to set config source: %w", err)
	}

	aggregator := source.NewAggregator(configSource)

	proxyCfgs, visitorCfgs, err := aggregator.Load()
	if err != nil {
		return fmt.Errorf("failed to load config from sources: %w", err)
	}

	proxyCfgs, visitorCfgs = config.FilterClientConfigurers(result.Common, proxyCfgs, visitorCfgs)
	proxyCfgs = config.CompleteProxyConfigurers(proxyCfgs)
	visitorCfgs = config.CompleteVisitorConfigurers(visitorCfgs)

	unsafeFeatures := security.NewUnsafeFeatures(allowUnsafe)
	warning, err := validation.ValidateAllClientConfig(result.Common, proxyCfgs, visitorCfgs, unsafeFeatures)
	if warning != nil {
		fmt.Printf("WARNING: %v\n", warning)
	}
	if err != nil {
		return err
	}

	return startService(result.Common, aggregator, unsafeFeatures, cfgFilePath)
}

func startService(
	cfg *v1.ClientCommonConfig,
	aggregator *source.Aggregator,
	unsafeFeatures *security.UnsafeFeatures,
	cfgFile string,
) error {
	log.InitLogger(cfg.Log.To, cfg.Log.Level, int(cfg.Log.MaxDays), cfg.Log.DisablePrintColor)

	if txtDomain != "" {
		log.Infof("[txtdomain] endpoint will be resolved from TXT record of %q", txtDomain)
	}

	if cfgFile != "" {
		log.Infof("start frpc-txtdomain service for config file [%s]", cfgFile)
		defer log.Infof("frpc-txtdomain service for config file [%s] stopped", cfgFile)
	}

	svr, err := tclient.NewService(tclient.ServiceOptions{
		Common:                 cfg,
		ConfigSourceAggregator: aggregator,
		UnsafeFeatures:         unsafeFeatures,
		ConfigFilePath:         cfgFile,
		TxtDomain: tclient.Options{
			Domain:          txtDomain,
			RefreshInterval: txtDomainInterval,
			ApplyProtocol:   txtDomainProtocol,
		},
	})
	if err != nil {
		return err
	}

	shouldGracefulClose := cfg.Transport.Protocol == "kcp" || cfg.Transport.Protocol == "quic"
	if shouldGracefulClose {
		go handleTermSignal(svr)
	}
	return svr.Run(context.Background())
}
