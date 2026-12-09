package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/HwPlat/homework-service/internal/domain"
)

const originalSnapshotName = "homework-platform-original.xlsx"
const updatedSnapshotName = "homework-platform-updated.xlsx"

func (s *Service) Execute(ctx context.Context, opt Options) error {
	// download table
	data, err := s.tableStorage.Download(ctx, opt.TablePath)
	if err != nil {
		return err
	}
	slog.Info("таблица скачана", "path", opt.TablePath)

	// save original table
	err = s.fileWriter.Save(originalSnapshotName, data)
	if err != nil {
		return err
	}

	// parse and validate table
	table, err := s.tableProcessor.Parse(data, opt.SheetName, opt.HomeworkCount)
	if err != nil {
		return err
	}
	slog.Info("из таблицы прочитано студентов", "count", len(table.Rows))

	// check homeworks
	checkResult := checkHomeworks(ctx, opt, s.githubClient, table, s.reviewSender)

	// read and process Kafka results
	var reviewResults []domain.AIReviewResult
	var reviewBatch ReviewBatch
	if s.reviewReceiver != nil {
		reviewBatch, err = s.reviewReceiver.ReadReviewResults(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("не удалось прочитать результаты Kafka, используются только данные GitHub", "err", err)
			reviewBatch = nil
		} else {
			reviewResults = reviewBatch.Results()
		}
	}

	// compare AI reviewer results with results in table from github (and log conflicts)
	homeworkResults, conflicts := compareReviews(
		table,
		checkResult.homeworkUpdates,
		reviewResults,
		opt.HomeworkCount,
	)
	for _, conflict := range conflicts {
		slog.Warn("расхождение результатов ревью", "details", conflict)
	}

	// download the latest table
	slog.Debug("таблица повторно скачивается перед объединением изменений")
	freshData, err := s.tableStorage.Download(ctx, opt.TablePath)
	if err != nil {
		return fmt.Errorf("не удалось повторно скачать таблицу: %w", err)
	}

	// merge updates with the latest table
	mergeResult, err := s.tableProcessor.Merge(data, freshData, table, opt.SheetName,
		opt.HomeworkCount, checkResult.checkedRepositoryRows, homeworkResults, checkResult.cellIssues)
	if err != nil {
		return fmt.Errorf("не удалось объединить изменения таблицы: %w", err)
	}
	for _, conflict := range mergeResult.Conflicts {
		slog.Warn("изменение сервиса пропущено", "details", conflict)
	}
	if !mergeResult.HasChanges {
		slog.Info("таблица не изменилась, загрузка не требуется")
		if reviewBatch != nil {
			err := reviewBatch.Commit(ctx)
			if err != nil {
				return err
			}
		}
		return nil
	}
	updatedData := mergeResult.Data
	slog.Debug("изменения сервиса объединены со свежей таблицей")

	// save updated table
	err = s.fileWriter.Save(updatedSnapshotName, updatedData)
	if err != nil {
		return err
	}

	// upload updated table
	slog.Info("начата загрузка обновлённой таблицы", "path", opt.TablePath)
	if err := s.tableStorage.Upload(ctx, opt.TablePath, updatedData, true); err != nil {
		return fmt.Errorf("не удалось загрузить обновлённую таблицу: %w", err)
	}
	slog.Info("обновлённая таблица загружена", "path", opt.TablePath)

	// commit offsets of processed Kafka messages
	if reviewBatch != nil {
		err = reviewBatch.Commit(ctx)
		if err != nil {
			return err
		}
	}

	return nil
}
