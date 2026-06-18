package worker

import (
	"errors"
	"strings"
)

type ProviderErrorKind string

const (
	ProviderErrorBadBody      ProviderErrorKind = "bad-body"
	ProviderErrorRefreshToken ProviderErrorKind = "refresh-token"
	ProviderErrorRetry        ProviderErrorKind = "retry"
)

type ProviderErrorClassification struct {
	Kind    ProviderErrorKind
	Message string
}

type ProviderPublishError struct {
	Provider string
	Status   int
	Body     string
	Kind     ProviderErrorKind
	Message  string
	Err      error
}

func NewProviderPublishError(provider string, status int, body string, err error) *ProviderPublishError {
	classification, ok := ClassifyProviderPublishError(provider, status, body)
	if !ok {
		classification = ProviderErrorClassification{Kind: ProviderErrorBadBody, Message: providerErrorMessage(body, err)}
	}
	return &ProviderPublishError{
		Provider: provider,
		Status:   status,
		Body:     body,
		Kind:     classification.Kind,
		Message:  classification.Message,
		Err:      err,
	}
}

func (e *ProviderPublishError) Error() string {
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "provider publish failed"
}

func (e *ProviderPublishError) Unwrap() error {
	return e.Err
}

func ClassifyProviderPublishError(provider string, status int, body string) (ProviderErrorClassification, bool) {
	normalized := normalizeProviderForErrors(provider)
	for _, rule := range providerErrorRules {
		if rule.status != 0 && rule.status != status {
			continue
		}
		if len(rule.providers) > 0 && !containsString(rule.providers, normalized) {
			continue
		}
		if !bodyContainsAll(body, rule.contains) {
			continue
		}
		return ProviderErrorClassification{Kind: rule.kind, Message: rule.message}, true
	}
	return ProviderErrorClassification{}, false
}

type providerErrorRule struct {
	providers []string
	contains  []string
	status    int
	kind      ProviderErrorKind
	message   string
}

var providerErrorRules = []providerErrorRule{
	{providers: []string{"x"}, contains: []string{"you are not permitted to perform this action"}, kind: ProviderErrorBadBody, message: "There is a problem posting, please edit your post and check character count and media attachments"},
	{providers: []string{"x"}, contains: []string{"service unavailable"}, kind: ProviderErrorRetry, message: "X is currently unavailable, please try again later"},
	{providers: []string{"x"}, contains: []string{"maximum of one cashtag"}, kind: ProviderErrorBadBody, message: "There can be maximum of one cashtag ($SYMBOL) per post"},
	{providers: []string{"x"}, contains: []string{"maximum of 4 items"}, kind: ProviderErrorBadBody, message: "There must be a maximum of 4 items per post"},
	{providers: []string{"x"}, contains: []string{"unsupported authentication"}, kind: ProviderErrorRefreshToken, message: "X authentication has expired, please reconnect your account"},
	{providers: []string{"x"}, contains: []string{"you are not allowed to create a tweet"}, kind: ProviderErrorBadBody, message: "You are not allowed to create a post with duplicate content"},
	{providers: []string{"x"}, contains: []string{"usage-capped"}, kind: ProviderErrorBadBody, message: "Posting failed - capped reached. Please try again later"},
	{providers: []string{"x"}, contains: []string{"user-suspended"}, kind: ProviderErrorBadBody, message: "Your X account has been suspended, please reconnect with another account"},
	{providers: []string{"x"}, contains: []string{"duplicate-rules"}, kind: ProviderErrorBadBody, message: "You have already posted this post, please wait before posting again"},
	{providers: []string{"x"}, contains: []string{"your account is not permitted to access this feature"}, kind: ProviderErrorBadBody, message: "X blocked your request"},
	{providers: []string{"x"}, contains: []string{"the tweet contains an invalid url"}, kind: ProviderErrorBadBody, message: "The Tweet contains a URL that is not allowed on X"},
	{providers: []string{"x"}, contains: []string{"not allowed to post a video longer than 2 minutes"}, kind: ProviderErrorBadBody, message: "The video you are trying to post is longer than 2 minutes, which is not allowed for this account"},

	{providers: []string{"threads"}, contains: []string{"error validating access token"}, kind: ProviderErrorRefreshToken, message: "Threads access token expired"},
	{providers: []string{"threads"}, contains: []string{"2207051"}, kind: ProviderErrorBadBody, message: "Error from Meta: We restrict certain activity to protect our community"},
	{providers: []string{"threads"}, contains: []string{"4279013"}, kind: ProviderErrorBadBody, message: "User restricted"},
	{providers: []string{"threads"}, contains: []string{"the media could not be fetched from this uri"}, kind: ProviderErrorBadBody, message: "One of the media URLs is invalid or inaccessible, make sure it's being uploaded to Gomposter first"},
	{providers: []string{"threads"}, contains: []string{"text must be at most 500 characters"}, kind: ProviderErrorBadBody, message: "Post text exceeds 500 characters limit"},

	{providers: []string{"facebook"}, contains: []string{"error validating access token"}, kind: ProviderErrorRefreshToken, message: "Please re-authenticate your Facebook account"},
	{providers: []string{"facebook"}, contains: []string{"revoked_access_token"}, kind: ProviderErrorRefreshToken, message: "Access token has been revoked, please re-authenticate"},
	{providers: []string{"facebook"}, contains: []string{"1404078"}, kind: ProviderErrorRefreshToken, message: "Page publishing authorization required, please re-authenticate"},
	{providers: []string{"facebook"}, contains: []string{"490"}, kind: ProviderErrorRefreshToken, message: "Access token expired, please re-authenticate"},
	{providers: []string{"facebook"}, contains: []string{"1366046"}, kind: ProviderErrorBadBody, message: "Photos should be smaller than 4 MB and saved as JPG, PNG"},
	{providers: []string{"facebook"}, contains: []string{"1390008"}, kind: ProviderErrorBadBody, message: "You are posting too fast, please slow down"},
	{providers: []string{"facebook"}, contains: []string{"1346003"}, kind: ProviderErrorBadBody, message: "Content flagged as abusive by Facebook"},
	{providers: []string{"facebook"}, contains: []string{"1404006"}, kind: ProviderErrorBadBody, message: "We couldn't post your comment, A security check in facebook required to proceed."},
	{providers: []string{"facebook"}, contains: []string{"2069019"}, kind: ProviderErrorBadBody, message: "Invalid file"},
	{providers: []string{"facebook"}, contains: []string{"1404102"}, kind: ProviderErrorBadBody, message: "Content violates Facebook Community Standards"},
	{providers: []string{"facebook"}, contains: []string{"1366051"}, kind: ProviderErrorBadBody, message: "These photos were already posted."},
	{providers: []string{"facebook"}, contains: []string{"1609008"}, kind: ProviderErrorBadBody, message: "Cannot post Facebook.com links"},
	{providers: []string{"facebook"}, contains: []string{"2061006"}, kind: ProviderErrorBadBody, message: "Invalid URL format in post content"},
	{providers: []string{"facebook"}, contains: []string{"1349125"}, kind: ProviderErrorBadBody, message: "Invalid content format"},
	{providers: []string{"facebook"}, contains: []string{"1404112"}, kind: ProviderErrorBadBody, message: "For security reasons, your account has limited access to the site for a few days"},
	{providers: []string{"facebook"}, contains: []string{"name parameter too long"}, kind: ProviderErrorBadBody, message: "Post content is too long"},
	{providers: []string{"facebook"}, contains: []string{"1363047"}, kind: ProviderErrorBadBody, message: "Facebook service temporarily unavailable"},
	{providers: []string{"facebook"}, contains: []string{"1609010"}, kind: ProviderErrorBadBody, message: "Facebook service temporarily unavailable"},
	{providers: []string{"facebook"}, contains: []string{"4854002"}, kind: ProviderErrorBadBody, message: "Confirm your identity before you can publish as this Page. Open the Facebook app on your phone and follow the instructions"},
	{providers: []string{"facebook"}, contains: []string{"(#100) no permission to publish the video"}, kind: ProviderErrorBadBody, message: "Facebook return: No permission to publish the video"},
	{providers: []string{"facebook"}, status: 401, kind: ProviderErrorBadBody, message: "An unknown error occurred, please try again later or contact support"},

	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"an unknown error occurred"}, kind: ProviderErrorRetry, message: "An unknown error occurred, please try again later"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"revoked_access_token"}, kind: ProviderErrorRefreshToken, message: "Something is wrong with your connected user, please re-authenticate"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{`"error_subcode":33`}, kind: ProviderErrorRefreshToken, message: "Something is wrong with your connected user, please re-authenticate"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"the user is not an instagram business"}, kind: ProviderErrorRefreshToken, message: "Your Instagram account is not a business account, please convert it to a business account"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"session has been invalidated"}, kind: ProviderErrorRefreshToken, message: "You session has been invalidated, this can usually happen from frequent posting, please re-authenticate, and wait 1-2 days before posting again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207081"}, kind: ProviderErrorBadBody, message: "This account doesn't support Trial Reels"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207050"}, kind: ProviderErrorBadBody, message: "Instagram user is restricted"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207003"}, kind: ProviderErrorBadBody, message: "Timeout downloading media, please try again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207020"}, kind: ProviderErrorBadBody, message: "Media expired, please upload again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207032"}, kind: ProviderErrorBadBody, message: "Failed to create media, please try again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207053"}, kind: ProviderErrorBadBody, message: "Unknown upload error, please try again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207052"}, kind: ProviderErrorBadBody, message: "Media fetch failed, please try again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207057"}, kind: ProviderErrorBadBody, message: "Invalid thumbnail offset for video"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207026"}, kind: ProviderErrorBadBody, message: "Unsupported video format"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207023"}, kind: ProviderErrorBadBody, message: "Unknown media type"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207006"}, kind: ProviderErrorBadBody, message: "Media not found, please upload again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207008"}, kind: ProviderErrorBadBody, message: "Media builder expired, please try again"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207028"}, kind: ProviderErrorBadBody, message: "Carousel validation failed"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207010"}, kind: ProviderErrorBadBody, message: "Caption is too long"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207035"}, kind: ProviderErrorBadBody, message: "Product tag positions not supported for videos"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207036"}, kind: ProviderErrorBadBody, message: "Product tag positions required for photos"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207037"}, kind: ProviderErrorBadBody, message: "Product tag validation failed"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207040"}, kind: ProviderErrorBadBody, message: "Too many product tags"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207004"}, kind: ProviderErrorBadBody, message: "Image is too large"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207005"}, kind: ProviderErrorBadBody, message: "Unsupported image format"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207009"}, kind: ProviderErrorBadBody, message: "Aspect ratio not supported, must be between 4:5 to 1.91:1"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"page request limit reached"}, kind: ProviderErrorBadBody, message: "Page posting for today is limited, please try again tomorrow"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207042"}, kind: ProviderErrorBadBody, message: "You have reached the maximum of 25 posts per day, allowed for your account"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"not enough permissions to post"}, kind: ProviderErrorBadBody, message: "Not enough permissions to post"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"36003"}, kind: ProviderErrorBadBody, message: "Aspect ratio not supported, must be between 4:5 to 1.91:1"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"190,"}, kind: ProviderErrorBadBody, message: "The account is missing some permissions to perform this action, please re-add the account and allow all permissions"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"36001"}, kind: ProviderErrorBadBody, message: "Invalid Instagram image resolution max: 1920x1080px"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207051"}, kind: ProviderErrorBadBody, message: "Instagram blocked your request"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207001"}, kind: ProviderErrorBadBody, message: "Instagram detected that your post is spam, please try again with different content"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207082"}, kind: ProviderErrorRetry, message: "Could not upload your media"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207077"}, kind: ProviderErrorBadBody, message: "Instagram Video download failed"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"too little or too many attachments"}, kind: ProviderErrorBadBody, message: "Instagram carousel should have between 2 and 10 media attachments"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"2207027"}, kind: ProviderErrorBadBody, message: "Unknown error, please try again later or contact support"},
	{providers: []string{"instagram", "instagram-standalone"}, contains: []string{"param collaborators is not allowed"}, kind: ProviderErrorBadBody, message: "Collaborators are not allowed for carousel"},

	{providers: []string{"discord"}, contains: []string{"50001"}, kind: ProviderErrorBadBody, message: "Bot doesn't have access to this channel"},
	{providers: []string{"discord"}, contains: []string{"50013"}, kind: ProviderErrorBadBody, message: "Bot lacks permission to send messages in this channel"},
	{providers: []string{"discord"}, contains: []string{"10003"}, kind: ProviderErrorBadBody, message: "Channel no longer exists"},
	{providers: []string{"discord"}, contains: []string{"40005"}, kind: ProviderErrorBadBody, message: "Attachment exceeds Discord's size limit"},
	{providers: []string{"discord"}, contains: []string{"20028"}, kind: ProviderErrorRetry, message: "Rate limited by Discord"},

	{providers: []string{"linkedin", "linkedin-page"}, contains: []string{"unable to obtain activity"}, kind: ProviderErrorRetry, message: "Unable to obtain activity"},
	{providers: []string{"linkedin", "linkedin-page"}, contains: []string{"resource is forbidden"}, kind: ProviderErrorRetry, message: "Resource is forbidden"},
	{providers: []string{"linkedin", "linkedin-page"}, contains: []string{"service unavailable"}, kind: ProviderErrorRetry, message: "Resource is forbidden"},

	{providers: []string{"gmb"}, contains: []string{"unauthenticated"}, kind: ProviderErrorRefreshToken, message: "Please re-authenticate your Google My Business account"},
	{providers: []string{"gmb"}, contains: []string{"invalid_grant"}, kind: ProviderErrorRefreshToken, message: "Please re-authenticate your Google My Business account"},
	{providers: []string{"gmb"}, contains: []string{"unauthorized"}, kind: ProviderErrorRefreshToken, message: "Token expired or invalid, please reconnect your YouTube account."},
	{providers: []string{"gmb"}, contains: []string{"permission_denied"}, kind: ProviderErrorRefreshToken, message: "Permission denied. Please ensure you have access to this business location."},
	{providers: []string{"gmb"}, contains: []string{"not_found"}, kind: ProviderErrorBadBody, message: "Business location not found. It may have been deleted."},
	{providers: []string{"gmb"}, contains: []string{"invalid_argument"}, kind: ProviderErrorBadBody, message: "Invalid post content. Please check your post details."},
	{providers: []string{"gmb"}, contains: []string{"resource_exhausted"}, kind: ProviderErrorBadBody, message: "Rate limit exceeded. Please try again later."},

	{providers: []string{"tiktok"}, contains: []string{"access_token_invalid"}, kind: ProviderErrorRefreshToken, message: "Access token invalid, please re-authenticate your TikTok account"},
	{providers: []string{"tiktok"}, contains: []string{"scope_not_authorized"}, kind: ProviderErrorBadBody, message: "Missing required permissions, please re-authenticate with all scopes"},
	{providers: []string{"tiktok"}, contains: []string{"scope_permission_missed"}, kind: ProviderErrorBadBody, message: "Additional permissions required, please re-authenticate"},
	{providers: []string{"tiktok"}, contains: []string{"rate_limit_exceeded"}, kind: ProviderErrorBadBody, message: "TikTok API rate limit exceeded, please try again later"},
	{providers: []string{"tiktok"}, contains: []string{"file_format_check_failed"}, kind: ProviderErrorBadBody, message: "File format is invalid, please check video specifications"},
	{providers: []string{"tiktok"}, contains: []string{"app_version_check_failed"}, kind: ProviderErrorBadBody, message: "In order to use the TikTok upload feature, you have to update your app to the latest version"},
	{providers: []string{"tiktok"}, contains: []string{"duration_check_failed"}, kind: ProviderErrorBadBody, message: "Video duration is invalid, please check video specifications"},
	{providers: []string{"tiktok"}, contains: []string{"frame_rate_check_failed"}, kind: ProviderErrorBadBody, message: "Video frame rate is invalid, please check video specifications"},
	{providers: []string{"tiktok"}, contains: []string{"video_pull_failed"}, kind: ProviderErrorBadBody, message: "Failed to pull video from URL, please check the URL"},
	{providers: []string{"tiktok"}, contains: []string{"photo_pull_failed"}, kind: ProviderErrorBadBody, message: "Failed to pull photo from URL, please check the URL"},
	{providers: []string{"tiktok"}, contains: []string{"spam_risk_user_banned_from_posting"}, kind: ProviderErrorBadBody, message: "Account banned from posting, please check TikTok account status"},
	{providers: []string{"tiktok"}, contains: []string{"spam_risk_text"}, kind: ProviderErrorBadBody, message: "TikTok detected potential spam in the post text"},
	{providers: []string{"tiktok"}, contains: []string{"spam_risk_too_many_posts"}, kind: ProviderErrorBadBody, message: "TikTok says your daily post limit reached, please try again tomorrow"},
	{providers: []string{"tiktok"}, contains: []string{"spam_risk_too_many_pending_share"}, kind: ProviderErrorBadBody, message: "TikTok limits pending posts to 5 within any 24-hour period. Please check your TikTok inbox in the TikTok mobile app and try again after 24 hours."},
	{providers: []string{"tiktok"}, contains: []string{"spam_risk"}, kind: ProviderErrorBadBody, message: "TikTok detected potential spam"},
	{providers: []string{"tiktok"}, contains: []string{"reached_active_user_cap"}, kind: ProviderErrorBadBody, message: "Daily active user quota reached, please try again later"},
	{providers: []string{"tiktok"}, contains: []string{"unaudited_client_can_only_post_to_private_accounts"}, kind: ProviderErrorBadBody, message: "App not approved for public posting, contact support"},
	{providers: []string{"tiktok"}, contains: []string{"url_ownership_unverified"}, kind: ProviderErrorBadBody, message: "You have to upload the picture/video to Gomposter when sending a URL"},
	{providers: []string{"tiktok"}, contains: []string{"privacy_level_option_mismatch"}, kind: ProviderErrorBadBody, message: "Privacy level mismatch, please check privacy settings"},
	{providers: []string{"tiktok"}, contains: []string{"invalid_file_upload"}, kind: ProviderErrorBadBody, message: "Invalid file format or specifications not met"},
	{providers: []string{"tiktok"}, contains: []string{"invalid_params"}, kind: ProviderErrorBadBody, message: "Invalid request parameters, please check content format"},
	{providers: []string{"tiktok"}, contains: []string{"internal"}, kind: ProviderErrorBadBody, message: "There is a problem with TikTok servers, please try again later"},
	{providers: []string{"tiktok"}, contains: []string{"picture_size_check_failed"}, kind: ProviderErrorBadBody, message: "Video must be at least 720p, Picture must no exceed 1080p"},
	{providers: []string{"tiktok"}, contains: []string{"tiktok api error"}, kind: ProviderErrorBadBody, message: "TikTok API error, please try again"},

	{providers: []string{"youtube"}, contains: []string{"invalidtags"}, kind: ProviderErrorBadBody, message: "The maximum allowed is 500 characters in total."},
	{providers: []string{"youtube"}, contains: []string{"invalidtitle"}, kind: ProviderErrorBadBody, message: "We have uploaded your video but we could not set the title. Title is too long."},
	{providers: []string{"youtube"}, contains: []string{"invaliddescription"}, kind: ProviderErrorBadBody, message: "Your video description is invalid, it may contain disallowed characters such as < or >."},
	{providers: []string{"youtube"}, contains: []string{"invalidcategoryid"}, kind: ProviderErrorBadBody, message: "The selected video category is invalid."},
	{providers: []string{"youtube"}, contains: []string{"invalidpublishat"}, kind: ProviderErrorBadBody, message: "The scheduled publishing time is invalid."},
	{providers: []string{"youtube"}, contains: []string{"invalidrecordingdetails"}, kind: ProviderErrorBadBody, message: "The recording details for the video are invalid."},
	{providers: []string{"youtube"}, contains: []string{"invalidvideogamerating"}, kind: ProviderErrorBadBody, message: "The video game rating is invalid."},
	{providers: []string{"youtube"}, contains: []string{"invalidfilename"}, kind: ProviderErrorBadBody, message: "The video file name is invalid."},
	{providers: []string{"youtube"}, contains: []string{"defaultlanguagenotset"}, kind: ProviderErrorBadBody, message: "We could not set the localized video details because no default language is set."},
	{providers: []string{"youtube"}, contains: []string{"invalidvideometadata"}, kind: ProviderErrorBadBody, message: "Some of the video details are invalid, please review the title, description and tags."},
	{providers: []string{"youtube"}, contains: []string{"mediabodyrequired"}, kind: ProviderErrorBadBody, message: "The video file is missing or could not be read, please re-upload the video."},
	{providers: []string{"youtube"}, contains: []string{"imageformatunsupported"}, kind: ProviderErrorBadBody, message: "We have uploaded your video but the thumbnail format is not supported, please use JPEG or PNG."},
	{providers: []string{"youtube"}, contains: []string{"imagetootall"}, kind: ProviderErrorBadBody, message: "We have uploaded your video but the thumbnail image is too tall."},
	{providers: []string{"youtube"}, contains: []string{"imagetoowide"}, kind: ProviderErrorBadBody, message: "We have uploaded your video but the thumbnail image is too wide."},
	{providers: []string{"youtube"}, contains: []string{"ratelimitexceeded"}, kind: ProviderErrorBadBody, message: "You are sending requests too quickly, please wait a little while and try again."},
	{providers: []string{"youtube"}, contains: []string{"failedprecondition"}, kind: ProviderErrorBadBody, message: "We have uploaded your video but we could not set the thumbnail. Thumbnail size is too large."},
	{providers: []string{"youtube"}, contains: []string{"uploadlimitexceeded"}, kind: ProviderErrorBadBody, message: "You have reached your daily upload limit, please try again tomorrow."},
	{providers: []string{"youtube"}, contains: []string{"youtubesignuprequired"}, kind: ProviderErrorBadBody, message: "You have to link your youtube account to your google account first."},
	{providers: []string{"youtube"}, contains: []string{"youtube.thumbnail"}, kind: ProviderErrorBadBody, message: "Your account is not verified, we have uploaded your video but we could not set the thumbnail. Please verify your account and try again."},
	{providers: []string{"youtube"}, contains: []string{"unauthorized"}, kind: ProviderErrorRefreshToken, message: "Token expired or invalid, please reconnect your YouTube account."},
	{providers: []string{"youtube"}, contains: []string{"unauthenticated"}, kind: ProviderErrorRefreshToken, message: "Please re-authenticate your YouTube account"},
	{providers: []string{"youtube"}, contains: []string{"invalid_grant"}, kind: ProviderErrorRefreshToken, message: "Please re-authenticate your YouTube account"},

	{providers: []string{"pinterest"}, contains: []string{"constraint: maxitems=5"}, kind: ProviderErrorBadBody, message: "You can upload a maximum of 5 images per post on Pinterest."},
	{providers: []string{"pinterest"}, contains: []string{"unable to reach the url"}, kind: ProviderErrorRetry, message: "Pinterest was unable to reach the URL provided. Please check the link and try again."},
	{providers: []string{"pinterest"}, contains: []string{"does not match"}, kind: ProviderErrorBadBody, message: "The board ID must be a numeric string. Please check the board ID format."},
	{providers: []string{"pinterest"}, contains: []string{"board not found"}, kind: ProviderErrorBadBody, message: "The specified board was not found. Please check the board ID."},
	{providers: []string{"pinterest"}, contains: []string{"cover_image_url or cover_image_content_type"}, kind: ProviderErrorBadBody, message: "When uploading a video, you must add also an image to be used as a cover image."},

	{providers: []string{"wordpress"}, contains: []string{"rest_cannot_create"}, kind: ProviderErrorBadBody, message: "The connect user has insufficient permissions to create posts"},
	{providers: []string{"devto"}, contains: []string{"canonical url has already been taken"}, kind: ProviderErrorBadBody, message: "Canonical URL already exists"},
	{providers: []string{"skool"}, contains: []string{"must be admin or level"}, kind: ProviderErrorBadBody, message: "You can't post to this channel"},
	{providers: []string{"skool"}, contains: []string{"cannot post to this label"}, kind: ProviderErrorBadBody, message: "Cannot post to this label"},
	{providers: []string{"mewe"}, contains: []string{"unauthorized"}, kind: ProviderErrorRefreshToken, message: "Access token expired, please re-authenticate"},
	{providers: []string{"mewe"}, contains: []string{"enhance your calm"}, kind: ProviderErrorRetry, message: "Rate limited, retrying..."},
	{providers: []string{"mewe"}, contains: []string{"420"}, kind: ProviderErrorRetry, message: "Rate limited, retrying..."},
	{providers: []string{"mewe"}, contains: []string{"forbidden"}, kind: ProviderErrorBadBody, message: "Insufficient permissions for this action"},
	{providers: []string{"mastodon"}, contains: []string{"your login is currently disabled"}, kind: ProviderErrorRefreshToken, message: "Your login is currently disabled"},
	{providers: []string{"whop"}, contains: []string{"invalid_grant"}, kind: ProviderErrorRefreshToken, message: "Invalid token, please re-authenticate"},
	{providers: []string{"whop"}, contains: []string{"insufficient_scope"}, kind: ProviderErrorRefreshToken, message: "Insufficient permissions, please re-authenticate with required scopes"},
	{providers: []string{"whop"}, contains: []string{"invalid_request"}, kind: ProviderErrorBadBody, message: "Invalid request parameters"},
	{providers: []string{"whop"}, contains: []string{"not_found"}, kind: ProviderErrorBadBody, message: "Forum or experience not found"},
}

func normalizeProviderForErrors(provider string) string {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	switch {
	case strings.HasPrefix(normalized, "linkedin"):
		return "linkedin"
	case strings.HasPrefix(normalized, "instagram-standalone"):
		return "instagram-standalone"
	default:
		return normalized
	}
}

func bodyContainsAll(body string, needles []string) bool {
	lowerBody := strings.ToLower(body)
	for _, needle := range needles {
		if !strings.Contains(lowerBody, strings.ToLower(needle)) {
			return false
		}
	}
	return true
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func providerErrorMessage(body string, err error) string {
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		return err.Error()
	}
	if strings.TrimSpace(body) != "" {
		return strings.TrimSpace(body)
	}
	return "Unknown Error"
}

func providerPublishError(err error, provider string) *ProviderPublishError {
	var publishErr *ProviderPublishError
	if errors.As(err, &publishErr) {
		if publishErr.Provider == "" {
			publishErr.Provider = provider
		}
		if publishErr.Kind == "" {
			classification, ok := ClassifyProviderPublishError(publishErr.Provider, publishErr.Status, publishErr.Body)
			if ok {
				publishErr.Kind = classification.Kind
				publishErr.Message = classification.Message
			}
		}
		return publishErr
	}
	return NewProviderPublishError(provider, 0, "", err)
}
