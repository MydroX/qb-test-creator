package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

type LogContainer struct {
	Params json.RawMessage `json:"_params"`
	Result json.RawMessage `json:"_result"`
}

type OutputEntry struct {
	Param  json.RawMessage `json:"param"`
	Result json.RawMessage `json:"result"`
}

const prefix = "qb-test-"

var (
	inputFile  string
	outputFile string
	maxResults int
)

var rootCmd = &cobra.Command{
	Use:   "qb-test-creator",
	Short: "Generate unique test data from query logs",
	Long:  `Deduplicates query logs based on structure and generates a JSON test data file.`,
	Args:  cobra.NoArgs,
	Run:   run,
}

func init() {
	rootCmd.Flags().StringVarP(&inputFile, "input", "i", "", "Input log file (required)")
	rootCmd.Flags().StringVarP(&outputFile, "output", "o", "", "Output JSON file (required)")
	rootCmd.Flags().IntVarP(&maxResults, "limit", "l", 0, "Maximum number of results (0 = unlimited)")
	rootCmd.MarkFlagRequired("input")
	rootCmd.MarkFlagRequired("output")
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cmd *cobra.Command, args []string) {
	inFile, err := os.Open(inputFile)
	if err != nil {
		panic(err)
	}
	defer inFile.Close()

	outFile, err := os.Create(outputFile)
	if err != nil {
		panic(err)
	}
	defer outFile.Close()

	scanner := bufio.NewScanner(inFile)

	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 512*1024)

	valueRemover := regexp.MustCompile(`"value":"[^"]*"`)
	numberMasker := regexp.MustCompile(`\d+`)
	emailMasker := regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	seenTemplates := make(map[string]bool)
	uniqueLogs := make(map[string]OutputEntry)

	countTotal := 0
	countKept := 0

	for scanner.Scan() {
		countTotal++
		lineBytes := append([]byte(nil), scanner.Bytes()...)

		var log LogContainer
		if err := json.Unmarshal(lineBytes, &log); err != nil {
			continue
		}

		maskedLine := emailMasker.ReplaceAllString(string(lineBytes), "user@example.com")

		var maskedLog LogContainer
		if err := json.Unmarshal([]byte(maskedLine), &maskedLog); err != nil {
			continue
		}

		withoutValues := valueRemover.ReplaceAllString(string(maskedLog.Params), `"value":""`)
		maskedParams := numberMasker.ReplaceAllString(withoutValues, "N")
		normalizedParams := strings.ReplaceAll(maskedParams, " ", "")
		fingerprint := normalizedParams

		if seenTemplates[fingerprint] {
			continue
		}

		seenTemplates[fingerprint] = true
		countKept++
		uniqueLogs[fmt.Sprintf("%s%d", prefix, countKept)] = OutputEntry{
			Param:  maskedLog.Params,
			Result: maskedLog.Result,
		}

		if maxResults > 0 && countKept >= maxResults {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "reading standard input:", err)
	}

	jsonOutput, err := json.MarshalIndent(uniqueLogs, "", "  ")
	if err != nil {
		panic(err)
	}

	writer := bufio.NewWriter(outFile)
	writer.Write(jsonOutput)
	writer.Flush()

	fmt.Printf("Done! Processed %d lines. Saved %d unique logs.\n", countTotal, countKept)
}
