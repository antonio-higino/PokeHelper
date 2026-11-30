package main

import (
	"context"
	"errors"
	"sort"

	pb "github.com/antonio-higino/pokehelper/rpc/gen/pokehelper/recommendation/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type grpcAdapter struct {
	pb.UnimplementedRecommendationServiceServer
	domain *Server
}

func grpcError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	case errors.Is(err, errInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, errNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, errUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, "recommendations failed")
	}
}

func teamFromMembers(members []*pb.TeamMember) []Pokemon {
	team := make([]Pokemon, len(members))
	for i, member := range members {
		slots := make([]PokemonTypeSlot, len(member.GetTypes()))
		for j, name := range member.GetTypes() {
			slots[j] = PokemonTypeSlot{Slot: j + 1, Type: NamedResource{Name: name}}
		}
		team[i] = Pokemon{ID: int(member.GetId()), Name: member.GetName(), Types: slots}
	}
	return team
}

func typeNames(pokemon Pokemon) []string {
	names := make([]string, len(pokemon.Types))
	for i, slot := range pokemon.Types {
		names[i] = slot.Type.Name
	}
	return names
}

func spriteURL(pokemon Pokemon) string {
	url, _ := pokemon.Sprites["front_default"].(string)
	return url
}

func (a *grpcAdapter) AnalyzeTeam(ctx context.Context, r *pb.AnalyzeTeamRequest) (*pb.AnalyzeTeamResponse, error) {
	analysis, err := a.domain.analyze(ctx, teamFromMembers(r.GetMembers()))
	if err != nil {
		return nil, grpcError(err)
	}
	attackingTypes := make([]string, 0, len(analysis.Coverage))
	for name := range analysis.Coverage {
		attackingTypes = append(attackingTypes, name)
	}
	sort.Strings(attackingTypes)
	response := &pb.AnalyzeTeamResponse{}
	for _, name := range attackingTypes {
		c := analysis.Coverage[name]
		response.Coverage = append(response.Coverage, &pb.TypeCoverage{
			AttackingType: name,
			Immune:        int32(c.Immune),
			VeryResistant: int32(c.VeryResistant),
			Resistant:     int32(c.Resistant),
			Neutral:       int32(c.Neutral),
			Weak:          int32(c.Weak),
			VeryWeak:      int32(c.VeryWeak),
		})
	}
	for _, recommendation := range analysis.RecommendedTypes {
		response.RecommendedTypes = append(response.RecommendedTypes, &pb.TypeRecommendation{
			Type:  recommendation.Type,
			Score: int32(recommendation.Score),
		})
	}
	return response, nil
}

func (a *grpcAdapter) RecommendPokemon(ctx context.Context, r *pb.RecommendPokemonRequest) (*pb.RecommendPokemonResponse, error) {
	candidates, err := a.domain.recommend(ctx, teamFromMembers(r.GetMembers()), r.GetType())
	if err != nil {
		return nil, grpcError(err)
	}
	response := &pb.RecommendPokemonResponse{}
	for _, candidate := range candidates {
		response.Candidates = append(response.Candidates, &pb.PokemonCandidate{
			Id:              int32(candidate.Pokemon.ID),
			Name:            candidate.Pokemon.Name,
			Types:           typeNames(candidate.Pokemon),
			BaseStatTotal:   int32(candidate.BST),
			CombinationRank: int32(candidate.CombinationRank),
			SpriteUrl:       spriteURL(candidate.Pokemon),
		})
	}
	return response, nil
}
