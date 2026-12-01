package usecase

type Service struct {
	tableStorage   TableStorage
	githubClient   GitHubClient
	reviewSender   ReviewSender
	reviewReceiver ReviewReceiver
	tableProcessor TableProcessor
	fileWriter     FileWriter
}

func New(tableStorage TableStorage, githubClient GitHubClient, reviewSender ReviewSender,
	reviewReceiver ReviewReceiver, tableProcessor TableProcessor, fileWriter FileWriter) *Service {
	return &Service{
		tableStorage:   tableStorage,
		githubClient:   githubClient,
		reviewSender:   reviewSender,
		reviewReceiver: reviewReceiver,
		tableProcessor: tableProcessor,
		fileWriter:     fileWriter,
	}
}
