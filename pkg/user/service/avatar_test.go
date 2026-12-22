package user_service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

type avatarPictureClientFunc func(context.Context, types.JID, *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error)

func (f avatarPictureClientFunc) GetProfilePictureInfo(ctx context.Context, jid types.JID, params *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error) {
	return f(ctx, jid, params)
}

func TestGetAvatarPictureCommunityFallback(t *testing.T) {
	group := types.NewJID("120363000000000001", types.GroupServer)
	phone := types.NewJID("14155550100", types.DefaultUserServer)
	lid := types.NewJID("123", types.HiddenUserServer)
	photo := &types.ProfilePictureInfo{URL: "https://example.test/photo", ID: "photo"}
	unauthorized := fmt.Errorf("profile query: %w", whatsmeow.ErrProfilePictureUnauthorized)

	for _, tc := range []struct {
		name         string
		jid          types.JID
		firstPic     *types.ProfilePictureInfo
		firstErr     error
		communityPic *types.ProfilePictureInfo
		communityErr error
		wantPic      *types.ProfilePictureInfo
		wantErr      error
		wantCalls    int
	}{
		{"ordinary group", group, photo, nil, nil, nil, photo, nil, 1},
		{"community", group, nil, unauthorized, photo, nil, photo, nil, 2},
		{"private group", group, nil, unauthorized, nil, whatsmeow.ErrProfilePictureUnauthorized, nil, unauthorized, 2},
		{"community absent picture", group, nil, unauthorized, nil, whatsmeow.ErrProfilePictureNotSet, nil, unauthorized, 2},
		{"community empty response", group, nil, unauthorized, nil, nil, nil, unauthorized, 2},
		{"community missing URL", group, nil, unauthorized, &types.ProfilePictureInfo{URL: " "}, nil, nil, unauthorized, 2},
		{"group absent picture", group, nil, whatsmeow.ErrProfilePictureNotSet, nil, nil, nil, whatsmeow.ErrProfilePictureNotSet, 1},
		{"group rate limited", group, nil, whatsmeow.ErrIQRateOverLimit, nil, nil, nil, whatsmeow.ErrIQRateOverLimit, 1},
		{"group IQ timeout", group, nil, whatsmeow.ErrIQTimedOut, nil, nil, nil, whatsmeow.ErrIQTimedOut, 1},
		{"private contact", phone, nil, unauthorized, nil, nil, nil, unauthorized, 1},
		{"private LID", lid, nil, unauthorized, nil, nil, nil, unauthorized, 1},
		{"contact photo", phone, photo, nil, nil, nil, photo, nil, 1},
	} {
		for _, preview := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/preview=%t", tc.name, preview), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				calls := 0
				client := avatarPictureClientFunc(func(gotCtx context.Context, jid types.JID, params *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error) {
					calls++
					if gotCtx != ctx || jid != tc.jid || params.Preview != preview || params.ExistingID != "" || params.IsCommunity != (calls > 1) {
						t.Fatalf("unexpected query %d: jid=%s params=%+v", calls, jid, params)
					}
					if calls == 1 {
						return tc.firstPic, tc.firstErr
					}
					return tc.communityPic, tc.communityErr
				})
				picture, err := getAvatarPicture(ctx, client, tc.jid, preview)
				if picture != tc.wantPic || err != tc.wantErr || calls != tc.wantCalls {
					t.Fatalf("picture=%+v err=%v calls=%d; want picture=%+v err=%v calls=%d", picture, err, calls, tc.wantPic, tc.wantErr, tc.wantCalls)
				}
			})
		}
	}
}

func TestGetAvatarPictureCancellation(t *testing.T) {
	group := types.NewJID("120363000000000001", types.GroupServer)
	for _, cancelOnCall := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("cancel on call %d", cancelOnCall), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if cancelOnCall == 0 {
				cancel()
			}
			calls := 0
			client := avatarPictureClientFunc(func(context.Context, types.JID, *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error) {
				calls++
				if calls == cancelOnCall {
					cancel()
				}
				if calls == 1 {
					return nil, whatsmeow.ErrProfilePictureUnauthorized
				}
				return &types.ProfilePictureInfo{URL: "https://example.test/photo"}, nil
			})
			picture, err := getAvatarPicture(ctx, client, group, true)
			if picture != nil || !errors.Is(err, context.Canceled) || calls != cancelOnCall {
				t.Fatalf("picture=%+v err=%v calls=%d", picture, err, calls)
			}
		})
	}
}
