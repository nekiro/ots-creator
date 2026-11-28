package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nekiro/ots-creator/internal/app"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// maxResults limits the rows of one list shown in the editor.
const maxResults = 5000

// errNoWindow is returned when a list is to be shown and no editor window
// runs (the stdio server works without one).
var errNoWindow = errors.New("no editor window is running: start the editor and turn on its MCP server (Settings > AI agents) to show results there")

// Results is a list of map positions shown in the editor's find panel: the
// user clicks a row to go to its tile.
type Results struct {
	Title string       `json:"title"`
	Items []ResultItem `json:"items"`
	// More is set when the list was cut at its limit.
	More bool `json:"more,omitempty"`
}

// ResultItem is one row of Results.
type ResultItem struct {
	Pos    otmap.Position `json:"pos"`
	Label  string         `json:"label"`
	Detail string         `json:"detail"`
}

type resultArg struct {
	Pos    Pos    `json:"pos"`
	Label  string `json:"label,omitempty" jsonschema:"what is there, e.g. an item name with its id"`
	Detail string `json:"detail,omitempty" jsonschema:"a short note shown after the label"`
}

type showResultsArgs struct {
	MapArg
	Title string      `json:"title" jsonschema:"what the list is, e.g. the searched item"`
	Items []resultArg `json:"items" jsonschema:"the positions to list, in the order to show"`
}

// showResults shows a list in the find panel of the editor.
func (s *Server) showResults(id int, results Results) error {
	if s.standalone {
		return errNoWindow
	}
	if results.Items == nil {
		results.Items = []ResultItem{}
	}
	s.notify(EventMap, Event{Kind: EventResults, ID: id, Results: &results})
	return nil
}

// findShown is the result of find_items with show.
type findShown struct {
	app.FindResult
	Shown   bool   `json:"shown,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// findTitle names a list of found items after the search.
func findTitle(args findArgs, found app.FindResult) string {
	switch {
	case args.Name != "":
		return "“" + args.Name + "”"
	case len(args.IDs) == 1 && len(found.Results) > 0:
		return found.Results[0].Name
	case len(args.IDs) == 1:
		return "item " + strconv.Itoa(args.IDs[0])
	case len(args.IDs) > 1:
		return strconv.Itoa(len(args.IDs)) + " items"
	case args.ActionID != 0:
		return "action id " + strconv.Itoa(args.ActionID)
	case args.UniqueID != 0:
		return "unique id " + strconv.Itoa(args.UniqueID)
	case args.Kind != "":
		return args.Kind
	}
	return "Found"
}

func findResults(title string, found app.FindResult) Results {
	results := Results{Title: title, More: found.More, Items: make([]ResultItem, 0, len(found.Results))}
	for _, result := range found.Results {
		results.Items = append(results.Items, ResultItem{Pos: result.Pos, Label: fmt.Sprintf("%s (%d)", result.Name, result.ID), Detail: result.Detail})
	}
	return results
}

func (s *Server) addResultTools(server *mcp.Server) {
	addTool(server, "show_results", "Shows a list of map positions to the user in the editor's find panel, with a title and a label per row; clicking a row goes to its tile. Use it to answer where things are (items, creatures, problems...). For items on the map find_items with show does it in one call.",
		func(_ context.Context, args showResultsArgs) (any, error) {
			id, err := s.mapID(args.MapID)
			if err != nil {
				return nil, err
			}
			if len(args.Items) > maxResults {
				return nil, fmt.Errorf("at most %d positions can be shown", maxResults)
			}
			results := Results{Title: args.Title, Items: make([]ResultItem, 0, len(args.Items))}
			for _, item := range args.Items {
				pos, err := item.Pos.position()
				if err != nil {
					return nil, err
				}
				results.Items = append(results.Items, ResultItem{Pos: pos, Label: item.Label, Detail: item.Detail})
			}
			if err := s.showResults(id, results); err != nil {
				return nil, err
			}
			return map[string]any{"mapId": id, "shown": len(results.Items)}, nil
		})
}
