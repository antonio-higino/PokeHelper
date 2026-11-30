package main

import (
	"context"
	"errors"

	pb "github.com/antonio-higino/pokehelper/rpc/gen/pokehelper/catalog/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type grpcAdapter struct {
	pb.UnimplementedCatalogServiceServer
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
		return status.Error(codes.Internal, "catalog failed")
	}
}

func (a *grpcAdapter) document(ctx context.Context, resource, identifier string) (*structpb.Struct, error) {
	data, err := a.domain.lookup(ctx, resource, identifier)
	if err != nil {
		return nil, grpcError(err)
	}
	document, err := structpb.NewStruct(data)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not encode document")
	}
	return document, nil
}

func (a *grpcAdapter) GetPokemon(ctx context.Context, r *pb.GetPokemonRequest) (*pb.GetPokemonResponse, error) {
	document, err := a.document(ctx, "/pokemon/", r.GetIdentifier())
	if err != nil {
		return nil, err
	}
	return &pb.GetPokemonResponse{Pokemon: document}, nil
}

func (a *grpcAdapter) GetSpecies(ctx context.Context, r *pb.GetSpeciesRequest) (*pb.GetSpeciesResponse, error) {
	document, err := a.document(ctx, "/pokemon-species/", r.GetIdentifier())
	if err != nil {
		return nil, err
	}
	return &pb.GetSpeciesResponse{Species: document}, nil
}

func (a *grpcAdapter) GetType(ctx context.Context, r *pb.GetTypeRequest) (*pb.GetTypeResponse, error) {
	document, err := a.document(ctx, "/type/", r.GetIdentifier())
	if err != nil {
		return nil, err
	}
	return &pb.GetTypeResponse{Type: document}, nil
}

func (a *grpcAdapter) ListTypes(ctx context.Context, _ *pb.ListTypesRequest) (*pb.ListTypesResponse, error) {
	data, err := a.domain.listTypes(ctx)
	if err != nil {
		return nil, grpcError(err)
	}
	items, _ := data["items"].([]any)
	types := make([]*structpb.Struct, 0, len(items))
	for _, item := range items {
		fields, _ := item.(map[string]any)
		document, err := structpb.NewStruct(fields)
		if err != nil {
			return nil, status.Error(codes.Internal, "could not encode document")
		}
		types = append(types, document)
	}
	return &pb.ListTypesResponse{Types: types}, nil
}
