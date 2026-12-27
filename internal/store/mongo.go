package store

import (
	"context"
	"log"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Store persists users and groups for /stats and logger reporting.
type Store struct {
	client  *mongo.Client
	users   *mongo.Collection
	chats   *mongo.Collection
	members *mongo.Collection

	mu      sync.Mutex
	memUser map[int64]bool
	memChat map[int64]bool
	memMemb map[int64]map[int64]bool
}

func New(mongoURL, dbName string) *Store {
	s := &Store{
		memUser: make(map[int64]bool),
		memChat: make(map[int64]bool),
		memMemb: make(map[int64]map[int64]bool),
	}
	if mongoURL == "" {
		log.Println("MONGO_URL not set — using in-memory stats store.")
		return s
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURL))
	if err != nil {
		log.Printf("MongoDB connect error: %v (falling back to memory)", err)
		return s
	}
	if err := client.Ping(ctx, nil); err != nil {
		log.Printf("MongoDB ping error: %v (falling back to memory)", err)
		_ = client.Disconnect(ctx)
		return s
	}
	if dbName == "" {
		dbName = "meow_banall"
	}
	db := client.Database(dbName)
	s.client = client
	s.users = db.Collection("users")
	s.chats = db.Collection("chats")
	s.members = db.Collection("group_members")
	log.Printf("MongoDB connected (db=%s).", dbName)
	return s
}

func (s *Store) Connected() bool {
	return s.client != nil
}

func (s *Store) AddUser(ctx context.Context, userID int64, firstName, username string) bool {
	if userID <= 0 {
		return false
	}
	s.mu.Lock()
	_, existed := s.memUser[userID]
	s.memUser[userID] = true
	s.mu.Unlock()

	if s.users == nil {
		return !existed
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := s.users.UpdateOne(
		cctx,
		bson.M{"user_id": userID},
		bson.M{
			"$set": bson.M{
				"user_id":    userID,
				"first_name": firstName,
				"username":   username,
				"updated_at": time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"joined_at": time.Now().UTC(),
			},
		},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		log.Printf("MongoDB AddUser error: %v", err)
		return !existed
	}
	return res.UpsertedCount > 0
}

func (s *Store) AddChat(ctx context.Context, chatID int64, title string) {
	if chatID >= 0 {
		return
	}
	s.mu.Lock()
	s.memChat[chatID] = true
	s.mu.Unlock()

	if s.chats == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := s.chats.UpdateOne(
		cctx,
		bson.M{"chat_id": chatID},
		bson.M{
			"$set": bson.M{
				"chat_id":    chatID,
				"title":      title,
				"updated_at": time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"added_at": time.Now().UTC(),
			},
		},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		log.Printf("MongoDB AddChat error: %v", err)
	}
}

func (s *Store) Counts(ctx context.Context) (users int64, chats int64) {
	if s.users != nil && s.chats != nil {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if u, err := s.users.CountDocuments(cctx, bson.M{}); err == nil {
			if c, err2 := s.chats.CountDocuments(cctx, bson.M{}); err2 == nil {
				return u, c
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.memUser)), int64(len(s.memChat))
}

func (s *Store) TrackGroupMember(ctx context.Context, chatID, userID int64) {
	if chatID >= 0 || userID <= 0 {
		return
	}
	s.mu.Lock()
	if s.memMemb[chatID] == nil {
		s.memMemb[chatID] = make(map[int64]bool)
	}
	s.memMemb[chatID][userID] = true
	s.mu.Unlock()

	if s.members == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = s.members.UpdateOne(
		cctx,
		bson.M{"chat_id": chatID, "user_id": userID},
		bson.M{"$set": bson.M{"chat_id": chatID, "user_id": userID, "updated_at": time.Now().UTC()}},
		options.Update().SetUpsert(true),
	)
}

func (s *Store) GetGroupMembers(ctx context.Context, chatID int64) []int64 {
	seen := make(map[int64]bool)
	s.mu.Lock()
	for uid := range s.memMemb[chatID] {
		seen[uid] = true
	}
	s.mu.Unlock()

	if s.members != nil {
		cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		cur, err := s.members.Find(cctx, bson.M{"chat_id": chatID})
		if err == nil {
			defer cur.Close(cctx)
			for cur.Next(cctx) {
				var doc struct {
					UserID int64 `bson:"user_id"`
				}
				if err := cur.Decode(&doc); err == nil && doc.UserID > 0 {
					seen[doc.UserID] = true
				}
			}
		}
	}
	out := make([]int64, 0, len(seen))
	for uid := range seen {
		out = append(out, uid)
	}
	return out
}

func (s *Store) ListUsers(ctx context.Context) []int64 {
	seen := make(map[int64]bool)
	s.mu.Lock()
	for uid := range s.memUser {
		seen[uid] = true
	}
	s.mu.Unlock()
	if s.users != nil {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cur, err := s.users.Find(cctx, bson.M{})
		if err == nil {
			defer cur.Close(cctx)
			for cur.Next(cctx) {
				var doc struct {
					UserID int64 `bson:"user_id"`
				}
				if err := cur.Decode(&doc); err == nil && doc.UserID > 0 {
					seen[doc.UserID] = true
				}
			}
		}
	}
	out := make([]int64, 0, len(seen))
	for uid := range seen {
		out = append(out, uid)
	}
	return out
}

func (s *Store) ListChats(ctx context.Context) []int64 {
	seen := make(map[int64]bool)
	s.mu.Lock()
	for cid := range s.memChat {
		seen[cid] = true
	}
	s.mu.Unlock()
	if s.chats != nil {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cur, err := s.chats.Find(cctx, bson.M{})
		if err == nil {
			defer cur.Close(cctx)
			for cur.Next(cctx) {
				var doc struct {
					ChatID int64 `bson:"chat_id"`
				}
				if err := cur.Decode(&doc); err == nil && doc.ChatID < 0 {
					seen[doc.ChatID] = true
				}
			}
		}
	}
	out := make([]int64, 0, len(seen))
	for cid := range seen {
		out = append(out, cid)
	}
	return out
}

func (s *Store) Close() {
	if s.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.client.Disconnect(ctx)
	}
}
