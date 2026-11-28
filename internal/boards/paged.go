package boards

import (
	"fmt"
	"net/url"

	"jobradar/internal/model"
)

// Paged boards have no single feed: list pages name the postings and each
// posting's description is one more request. They are crawled through the
// site-crawl frontier (pipeline.pagedPage); this file is the one place that
// knows which board reads which page.

// ListPage is what one list page of a paged board yields.
type ListPage = WorkdayList

// Posting is one row of a list page.
type Posting = WorkdayPosting

// MaxPagedPages bounds one crawl of a paged board.
const MaxPagedPages = WorkdayMaxPages

// Paged reports whether a board is crawled as list pages plus posting pages.
func Paged(boardType string) bool {
	switch boardType {
	case model.BoardWorkday, model.BoardDarwinbox, model.BoardSmartRecruiters, model.BoardAmazon, model.BoardEightfold, model.BoardApple, model.BoardOracle,
		model.BoardPhenom, model.BoardSitemap, model.BoardPyjamaHR:
		return true
	}
	return false
}

// IsListPage reports whether a task URL is a list page (as opposed to one posting).
func IsListPage(boardType, taskURL string) bool {
	u, err := url.Parse(taskURL)
	if err != nil {
		return false
	}
	switch boardType {
	case model.BoardDarwinbox:
		return isDarwinboxList(u)
	case model.BoardSmartRecruiters:
		return isSmartRecruitersList(u)
	case model.BoardAmazon:
		return isAmazonList(u)
	case model.BoardEightfold:
		return isEightfoldList(u)
	case model.BoardApple:
		return isAppleList(u)
	case model.BoardOracle:
		return isOracleList(u)
	case model.BoardPhenom:
		return isPhenomList(u)
	case model.BoardSitemap:
		return isSitemapList(u)
	case model.BoardPyjamaHR:
		return isPyjamahrList(u)
	}
	return IsWorkdayList(taskURL)
}

// ListFallback returns the page to read instead when a list page answered
// with status, or "" when the board has no other way in.
func ListFallback(boardType, taskURL string, status int) string {
	switch boardType {
	case model.BoardWorkday, "":
		return WorkdaySitemapFallback(taskURL, status)
	}
	return ""
}

// ParseListPage reads one list page. country ("" = no filter) narrows the
// crawl to one country on boards that can filter.
func ParseListPage(boardType string, body []byte, taskURL, country string) (ListPage, error) {
	u, err := url.Parse(taskURL)
	if err != nil {
		return ListPage{}, err
	}
	switch boardType {
	case model.BoardDarwinbox:
		return parseDarwinboxList(body, u)
	case model.BoardSmartRecruiters:
		return parseSmartRecruitersList(body, u, country)
	case model.BoardAmazon:
		return parseAmazonList(body, u, country)
	case model.BoardEightfold:
		return parseEightfoldList(body, u, country)
	case model.BoardApple:
		return parseAppleList(body, u, country)
	case model.BoardOracle:
		return parseOracleList(body, u, country)
	case model.BoardPhenom:
		return parsePhenomList(body, u, country)
	case model.BoardSitemap:
		return parseSitemapList(body, u)
	case model.BoardPyjamaHR:
		return parsePyjamahrList(body, u)
	case model.BoardWorkday, "":
		return ParseWorkdayList(body, taskURL, country)
	}
	return ListPage{}, fmt.Errorf("board type %q has no list pages", boardType)
}

// ParseJobPage reads one posting page.
func ParseJobPage(boardType string, body []byte, taskURL string) (model.RawJob, error) {
	u, err := url.Parse(taskURL)
	if err != nil {
		return model.RawJob{}, err
	}
	switch boardType {
	case model.BoardDarwinbox:
		return parseDarwinboxJob(body, u)
	case model.BoardSmartRecruiters:
		return parseSmartRecruitersJob(body, u)
	case model.BoardEightfold:
		return parseEightfoldJob(body, u)
	case model.BoardApple:
		return parseAppleJob(body, u)
	case model.BoardOracle:
		return parseOracleJob(body, u)
	case model.BoardPhenom:
		return parsePhenomJob(body, u)
	case model.BoardSitemap:
		return parseSitemapJob(body, u)
	case model.BoardPyjamaHR:
		return parsePyjamahrJob(body, u)
	case model.BoardWorkday, "":
		return ParseWorkdayJob(body, taskURL)
	}
	return model.RawJob{}, fmt.Errorf("board type %q has no posting pages", boardType)
}
