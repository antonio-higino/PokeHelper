package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "github.com/antonio-higino/pokehelper/rpc/gen/pokehelper/recommendation/v1"
	"github.com/antonio-higino/pokehelper/rpc/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const catalogTypes = `{"items":[
{"name":"electric","damage_relations":{"double_damage_from":[{"name":"ground"}]}},
{"name":"ground"},
{"name":"flying","damage_relations":{"no_damage_from":[{"name":"ground"}]},"pokemon":[{"pokemon":{"name":"pidgeot"}}]}]}`

func fakeCatalog(slow chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case slow != nil:
			<-r.Context().Done()
			slow <- struct{}{}
		case r.URL.Path == "/types":
			_, _ = w.Write([]byte(catalogTypes))
		case strings.HasPrefix(r.URL.Path, "/pokemon/"):
			_, _ = w.Write([]byte(`{"id":18,"name":"pidgeot","types":[{"slot":1,"type":{"name":"flying"}}],"stats":[{"base_stat":479}],"species":{"name":"pidgeot"},"sprites":{"front_default":"https://img/18.png"}}`))
		case strings.HasPrefix(r.URL.Path, "/species/"):
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func dial(t *testing.T, catalogURL string) pb.RecommendationServiceClient {
	domain := NewServer(catalogURL, nil)
	conn := testutil.Dial(t, "pokehelper.recommendation.v1.RecommendationService", func(s *grpc.Server) {
		pb.RegisterRecommendationServiceServer(s, &grpcAdapter{domain: domain})
	})
	return pb.NewRecommendationServiceClient(conn)
}

var pikachu = &pb.TeamMember{Id: 25, Name: "pikachu", Types: []string{"electric"}}

func TestRecommendationServiceGRPC(t *testing.T) {
	upstream := fakeCatalog(nil)
	defer upstream.Close()
	client := dial(t, upstream.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	analysis, err := client.AnalyzeTeam(ctx, &pb.AnalyzeTeamRequest{Members: []*pb.TeamMember{pikachu}})
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.GetCoverage()) != 3 || analysis.GetCoverage()[1].GetAttackingType() != "flying" {
		t.Fatalf("coverage must list every type sorted: %v", analysis.GetCoverage())
	}
	if ground := analysis.GetCoverage()[2]; ground.GetAttackingType() != "ground" || ground.GetWeak() != 1 {
		t.Fatalf("ground coverage: %v", ground)
	}
	if analysis.GetRecommendedTypes()[0].GetType() != "flying" {
		t.Fatalf("recommended types: %v", analysis.GetRecommendedTypes())
	}

	recommendation, err := client.RecommendPokemon(ctx, &pb.RecommendPokemonRequest{Members: []*pb.TeamMember{pikachu}, Type: "flying"})
	if err != nil {
		t.Fatal(err)
	}
	candidates := recommendation.GetCandidates()
	if len(candidates) != 1 || candidates[0].GetName() != "pidgeot" || candidates[0].GetBaseStatTotal() != 479 ||
		candidates[0].GetSpriteUrl() != "https://img/18.png" || candidates[0].GetTypes()[0] != "flying" {
		t.Fatalf("candidates: %v", candidates)
	}

	for _, invalid := range [][]*pb.TeamMember{nil, {pikachu, pikachu}} {
		_, err = client.AnalyzeTeam(ctx, &pb.AnalyzeTeamRequest{Members: invalid})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid team: %v", err)
		}
	}
	_, err = client.RecommendPokemon(ctx, &pb.RecommendPokemonRequest{Members: []*pb.TeamMember{pikachu}, Type: "unknown"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid type: %v", err)
	}

	upstream.Close()
	_, err = client.AnalyzeTeam(ctx, &pb.AnalyzeTeamRequest{Members: []*pb.TeamMember{pikachu}})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("catalog down: %v", err)
	}
}

func TestRecommendationServiceRespectsDeadline(t *testing.T) {
	canceled := make(chan struct{}, 1)
	upstream := fakeCatalog(canceled)
	defer upstream.Close()
	client := dial(t, upstream.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := client.AnalyzeTeam(ctx, &pb.AnalyzeTeamRequest{Members: []*pb.TeamMember{pikachu}})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("deadline: %v", err)
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("catalog did not receive cancellation")
	}
}
