package main

import (
"context"
"database/sql"
"fmt"
"log"
"os"
"time"

"github.com/google/uuid"
_ "github.com/lib/pq"

"github.com/jaantoniopenalver/gator/internal/config"
"github.com/jaantoniopenalver/gator/internal/database"
"github.com/jaantoniopenalver/gator/internal/rss"
)

type state struct {
db  *database.Queries
cfg *config.Config
}

type command struct {
name string
args []string
}

type commands struct {
handlers map[string]func(*state, command) error
}

func (c *commands) register(name string, f func(*state, command) error) {
c.handlers[name] = f
}

func (c *commands) run(s *state, cmd command) error {
handler, exists := c.handlers[cmd.name]
if !exists {
return fmt.Errorf("command %q not found", cmd.name)
}
return handler(s, cmd)
}

func middlewareLoggedIn(handler func(s *state, cmd command, user database.User) error) func(*state, command) error {
return func(s *state, cmd command) error {
user, err := s.db.GetUser(context.Background(), s.cfg.CurrentUserName)
if err != nil {
return fmt.Errorf("couldn't get current user: %w", err)
}
return handler(s, cmd, user)
}
}

func handlerLogin(s *state, cmd command) error {
if len(cmd.args) == 0 {
return fmt.Errorf("login command requires a username argument")
}

username := cmd.args[0]

// Check if user exists in database
_, err := s.db.GetUser(context.Background(), username)
if err != nil {
return fmt.Errorf("user %q does not exist", username)
}

err = s.cfg.SetUser(username)
if err != nil {
return err
}

fmt.Printf("Logged in as %s\n", username)
return nil
}

func handlerRegister(s *state, cmd command) error {
if len(cmd.args) == 0 {
return fmt.Errorf("register command requires a username argument")
}

username := cmd.args[0]

// Check if user already exists
_, err := s.db.GetUser(context.Background(), username)
if err == nil {
return fmt.Errorf("user %q already exists", username)
}

// Create new user
newUser, err := s.db.CreateUser(context.Background(), database.CreateUserParams{
ID:        uuid.New(),
CreatedAt: time.Now(),
UpdatedAt: time.Now(),
Name:      username,
})
if err != nil {
return fmt.Errorf("couldn't create user: %w", err)
}

// Set current user in config
err = s.cfg.SetUser(username)
if err != nil {
return err
}

fmt.Printf("User %q created successfully\n", username)
fmt.Printf("User data: %+v\n", newUser)
return nil
}

func handlerReset(s *state, cmd command) error {
err := s.db.DeleteAllUsers(context.Background())
if err != nil {
return fmt.Errorf("couldn't reset database: %w", err)
}

fmt.Println("Database reset successfully")
return nil
}

func handlerUsers(s *state, cmd command) error {
users, err := s.db.GetUsers(context.Background())
if err != nil {
return fmt.Errorf("couldn't get users: %w", err)
}

for _, user := range users {
if user.Name == s.cfg.CurrentUserName {
fmt.Printf("* %s (current)\n", user.Name)
} else {
fmt.Printf("* %s\n", user.Name)
}
}

return nil
}

func handlerAgg(s *state, cmd command) error {
feed, err := rss.FetchFeed(context.Background(), "https://www.wagslane.dev/index.xml")
if err != nil {
return fmt.Errorf("couldn't fetch feed: %w", err)
}

fmt.Printf("Feed: %+v\n", feed)
return nil
}

func handlerAddFeed(s *state, cmd command, user database.User) error {
if len(cmd.args) < 2 {
return fmt.Errorf("addfeed command requires name and url arguments")
}

name := cmd.args[0]
url := cmd.args[1]

// Create the feed
feed, err := s.db.CreateFeed(context.Background(), database.CreateFeedParams{
ID:        uuid.New(),
CreatedAt: time.Now(),
UpdatedAt: time.Now(),
Name:      name,
Url:       url,
UserID:    user.ID,
})
if err != nil {
return fmt.Errorf("couldn't create feed: %w", err)
}

// Automatically create a feed follow for the current user
feedFollow, err := s.db.CreateFeedFollow(context.Background(), database.CreateFeedFollowParams{
ID:        uuid.New(),
CreatedAt: time.Now(),
UpdatedAt: time.Now(),
UserID:    user.ID,
FeedID:    feed.ID,
})
if err != nil {
return fmt.Errorf("couldn't create feed follow: %w", err)
}

fmt.Printf("Feed created: %+v\n", feed)
fmt.Printf("Feed follow created: %s following %s\n", feedFollow.UserName, feedFollow.FeedName)
return nil
}

func handlerFeeds(s *state, cmd command) error {
feeds, err := s.db.GetFeeds(context.Background())
if err != nil {
return fmt.Errorf("couldn't get feeds: %w", err)
}

for _, feed := range feeds {
fmt.Printf("* %s\n", feed.Name)
fmt.Printf("  URL: %s\n", feed.Url)
fmt.Printf("  User: %s\n", feed.UserName)
}

return nil
}

func handlerFollow(s *state, cmd command, user database.User) error {
if len(cmd.args) == 0 {
return fmt.Errorf("follow command requires a feed URL argument")
}

feedUrl := cmd.args[0]

// Get the feed by URL
feed, err := s.db.GetFeedByUrl(context.Background(), feedUrl)
if err != nil {
return fmt.Errorf("couldn't get feed by URL: %w", err)
}

// Create feed follow
feedFollow, err := s.db.CreateFeedFollow(context.Background(), database.CreateFeedFollowParams{
ID:        uuid.New(),
CreatedAt: time.Now(),
UpdatedAt: time.Now(),
UserID:    user.ID,
FeedID:    feed.ID,
})
if err != nil {
return fmt.Errorf("couldn't create feed follow: %w", err)
}

fmt.Printf("%s is now following %s\n", feedFollow.UserName, feedFollow.FeedName)
return nil
}

func handlerFollowing(s *state, cmd command, user database.User) error {
// Get feed follows for user
feedFollows, err := s.db.GetFeedFollowsForUser(context.Background(), user.ID)
if err != nil {
return fmt.Errorf("couldn't get feed follows: %w", err)
}

fmt.Printf("%s is following:\n", user.Name)
for _, ff := range feedFollows {
fmt.Printf("* %s\n", ff.FeedName)
}

return nil
}

func handlerUnfollow(s *state, cmd command, user database.User) error {
if len(cmd.args) == 0 {
return fmt.Errorf("unfollow command requires a feed URL argument")
}

feedUrl := cmd.args[0]

// Get the feed by URL
feed, err := s.db.GetFeedByUrl(context.Background(), feedUrl)
if err != nil {
return fmt.Errorf("couldn't get feed by URL: %w", err)
}

// Delete feed follow
err = s.db.DeleteFeedFollow(context.Background(), database.DeleteFeedFollowParams{
UserID: user.ID,
FeedID: feed.ID,
})
if err != nil {
return fmt.Errorf("couldn't unfollow feed: %w", err)
}

fmt.Printf("%s has unfollowed %s\n", user.Name, feed.Name)
return nil
}

func main() {
// Read the config file
cfg, err := config.Read()
if err != nil {
log.Fatalf("Error reading config: %v", err)
}

// Open database connection
db, err := sql.Open("postgres", cfg.DbUrl)
if err != nil {
log.Fatalf("couldn't open database: %v", err)
}
defer db.Close()

// Create queries struct
dbQueries := database.New(db)

// Create state with database and config
appState := &state{
db:  dbQueries,
cfg: &cfg,
}

// Create commands map
cmds := &commands{
handlers: make(map[string]func(*state, command) error),
}

// Register handlers
cmds.register("login", handlerLogin)
cmds.register("register", handlerRegister)
cmds.register("reset", handlerReset)
cmds.register("users", handlerUsers)
cmds.register("agg", handlerAgg)
cmds.register("addfeed", middlewareLoggedIn(handlerAddFeed))
cmds.register("feeds", handlerFeeds)
cmds.register("follow", middlewareLoggedIn(handlerFollow))
cmds.register("following", middlewareLoggedIn(handlerFollowing))
cmds.register("unfollow", middlewareLoggedIn(handlerUnfollow))

// Parse command-line arguments
if len(os.Args) < 2 {
log.Fatal("not enough arguments provided")
}

cmdName := os.Args[1]
cmdArgs := os.Args[2:]

cmd := command{
name: cmdName,
args: cmdArgs,
}

// Run the command
err = cmds.run(appState, cmd)
if err != nil {
log.Fatalf("error running command: %v", err)
}
}
