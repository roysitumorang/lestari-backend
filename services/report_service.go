package services

import (
	"context"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type ReportService interface {
	FindProfitLoss(ctx context.Context, f *models.ReportFilter) ([]*models.ProfitLossRow, *models.ProfitLossSummary, int64, error)
	FindCashFlow(ctx context.Context, f *models.ReportFilter) ([]*models.CashFlowRow, *models.CashFlowSummary, int64, error)
	FindDailySales(ctx context.Context, f *models.ReportFilter) ([]*models.DailySalesRow, *models.DailySalesSummary, int64, error)
	FindSalesTransactions(ctx context.Context, f *models.ReportFilter) ([]*models.ReportSale, *models.SalesTransactionsSummary, int64, error)
	FindSalesByProduct(ctx context.Context, f *models.ReportFilter) ([]*models.SalesByProductRow, *models.SalesByProductSummary, int64, error)
	FindSalesByCategory(ctx context.Context, f *models.ReportFilter) ([]*models.SalesByCategoryRow, *models.SalesByCategorySummary, int64, error)
	FindDailyPurchases(ctx context.Context, f *models.ReportFilter) ([]*models.DailyPurchasesRow, *models.DailyPurchasesSummary, int64, error)
	FindPurchaseTransactions(ctx context.Context, f *models.ReportFilter) ([]*models.PurchaseTransactionsRow, *models.PurchaseTransactionsSummary, int64, error)
	FindCapital(ctx context.Context, f *models.ReportFilter) ([]*models.CapitalRow, *models.CapitalSummary, int64, error)
	FindSaleFees(ctx context.Context, f *models.ReportFilter) ([]*models.FeeRow, *models.FeeSummary, int64, error)
	FindTaxes(ctx context.Context, f *models.ReportFilter) ([]*models.TaxReportRow, *models.TaxReportSummary, int64, error)
	FindBranches(ctx context.Context, f *models.ReportFilter) ([]*models.BranchReportRow, *models.BranchReportSummary, int64, error)
	FindStockTransfers(ctx context.Context, f *models.ReportFilter) ([]*models.StockTransferReportRow, *models.ReportNoSummary, int64, error)
	FindStockTransferConfirmations(ctx context.Context, f *models.ReportFilter) ([]*models.StockTransferReportRow, *models.ReportNoSummary, int64, error)
	reportDetails
}

type reportService struct {
	reportRepository repositories.ReportRepository
}

func NewReportService(
	reportRepository repositories.ReportRepository,
) ReportService {
	return &reportService{
		reportRepository: reportRepository,
	}
}

func (q *reportService) FindProfitLoss(ctx context.Context, f *models.ReportFilter) ([]*models.ProfitLossRow, *models.ProfitLossSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindProfitLoss(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindCashFlow(ctx context.Context, f *models.ReportFilter) ([]*models.CashFlowRow, *models.CashFlowSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindCashFlow(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindDailySales(ctx context.Context, f *models.ReportFilter) ([]*models.DailySalesRow, *models.DailySalesSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindDailySales(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindSalesTransactions(ctx context.Context, f *models.ReportFilter) ([]*models.ReportSale, *models.SalesTransactionsSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindSalesTransactions(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindSalesByProduct(ctx context.Context, f *models.ReportFilter) ([]*models.SalesByProductRow, *models.SalesByProductSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindSalesByProduct(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindSalesByCategory(ctx context.Context, f *models.ReportFilter) ([]*models.SalesByCategoryRow, *models.SalesByCategorySummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindSalesByCategory(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindDailyPurchases(ctx context.Context, f *models.ReportFilter) ([]*models.DailyPurchasesRow, *models.DailyPurchasesSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindDailyPurchases(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindPurchaseTransactions(ctx context.Context, f *models.ReportFilter) ([]*models.PurchaseTransactionsRow, *models.PurchaseTransactionsSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindPurchaseTransactions(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindCapital(ctx context.Context, f *models.ReportFilter) ([]*models.CapitalRow, *models.CapitalSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindCapital(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindSaleFees(ctx context.Context, f *models.ReportFilter) ([]*models.FeeRow, *models.FeeSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindSaleFees(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindTaxes(ctx context.Context, f *models.ReportFilter) ([]*models.TaxReportRow, *models.TaxReportSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindTaxes(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindBranches(ctx context.Context, f *models.ReportFilter) ([]*models.BranchReportRow, *models.BranchReportSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindBranches(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindStockTransfers(ctx context.Context, f *models.ReportFilter) ([]*models.StockTransferReportRow, *models.ReportNoSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindStockTransfers(ctx, f)
	return response, summary, total, err
}

func (q *reportService) FindStockTransferConfirmations(ctx context.Context, f *models.ReportFilter) ([]*models.StockTransferReportRow, *models.ReportNoSummary, int64, error) {
	response, summary, total, err := q.reportRepository.FindStockTransferConfirmations(ctx, f)
	return response, summary, total, err
}
