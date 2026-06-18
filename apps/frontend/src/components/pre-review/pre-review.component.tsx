'use client';

import React, { FC, useCallback, useMemo, useState } from 'react';
import useSWR from 'swr';
import { Button } from '@gitroom/react/form/button';
import { useFetch } from '@gitroom/helpers/utils/custom.fetch';
import { useToaster } from '@gitroom/react/toaster/toaster';

type ReviewPost = {
  postId: string;
  integrationName?: string;
  providerIdentifier: string;
  content?: string;
};

type Review = {
  id: string;
  status: string;
  requestedPublishDate: string;
  submitterUserId?: string;
  decisionReason?: string;
  snapshot?: string;
  policySnapshot?: string;
  posts?: ReviewPost[];
};

type ReviewList = {
  data: Review[];
  has_more: boolean;
};

export const PreReviewComponent: FC<{ reviewId?: string }> = ({ reviewId }) => {
  const fetch = useFetch();
  const toaster = useToaster();
  const [selectedId, setSelectedId] = useState(reviewId || '');
  const [reason, setReason] = useState('');
  const [status, setStatus] = useState('PENDING');

  const loadReviews = useCallback(async () => {
    return (await (await fetch(`/reviews?status=${status}`)).json()) as ReviewList;
  }, [fetch, status]);

  const { data, mutate } = useSWR(`/reviews-${status}`, loadReviews, {
    revalidateOnFocus: false,
  });

  const loadDetail = useCallback(async () => {
    if (!selectedId) {
      return null;
    }
    return (await (await fetch(`/reviews/${selectedId}`)).json()) as Review;
  }, [fetch, selectedId]);

  const { data: detail, mutate: mutateDetail } = useSWR(
    selectedId ? `/reviews/${selectedId}` : null,
    loadDetail,
    { revalidateOnFocus: false }
  );

  const selected = detail || data?.data?.[0] || null;
  const selectedReviewId = selectedId || selected?.id || '';

  const snapshot = useMemo(() => {
    if (!selected?.snapshot) {
      return '';
    }
    try {
      return JSON.stringify(JSON.parse(selected.snapshot), null, 2);
    } catch {
      return selected.snapshot;
    }
  }, [selected?.snapshot]);

  const decide = useCallback(
    (action: 'approve' | 'reject' | 'changes-requested') => async () => {
      if (!selectedReviewId) {
        return;
      }
      const response = await fetch(`/reviews/${selectedReviewId}/${action}`, {
        method: 'POST',
        body: JSON.stringify({ reason }),
      });
      if (!response.ok) {
        toaster.show('Review decision failed', 'warning');
        return;
      }
      setReason('');
      await mutate();
      await mutateDetail();
      toaster.show('Review updated', 'success');
    },
    [fetch, mutate, mutateDetail, reason, selectedReviewId, toaster]
  );

  return (
    <div className="flex h-full min-h-[calc(100vh-80px)] flex-col gap-[16px] p-[24px] text-textColor">
      <div className="flex items-center gap-[12px]">
        {['PENDING', 'APPROVED', 'REJECTED', 'CHANGES_REQUESTED'].map((item) => (
          <button
            key={item}
            onClick={() => {
              setStatus(item);
              setSelectedId('');
            }}
            className={`h-[34px] rounded-[4px] border px-[12px] text-[13px] ${
              status === item
                ? 'border-customColor6 bg-customColor6 text-white'
                : 'border-newBorder bg-newBgColor'
            }`}
          >
            {item.replace('_', ' ')}
          </button>
        ))}
      </div>

      <div className="grid min-h-0 flex-1 grid-cols-[320px_1fr] gap-[16px] max-lg:grid-cols-1">
        <div className="min-h-0 overflow-auto border border-newBorder bg-newBgColor p-[12px]">
          <div className="mb-[12px] text-[18px] font-semibold">Review Queue</div>
          <div className="flex flex-col gap-[8px]">
            {(data?.data || []).map((review) => (
              <button
                key={review.id}
                onClick={() => setSelectedId(review.id)}
                className={`w-full rounded-[4px] border p-[12px] text-left ${
                  selectedReviewId === review.id
                    ? 'border-customColor6 bg-customColor6/10'
                    : 'border-newBorder bg-newBgColorInner'
                }`}
              >
                <div className="text-[13px] font-semibold">{review.status}</div>
                <div className="mt-[4px] text-[12px] text-customColor18">
                  {new Date(review.requestedPublishDate).toLocaleString()}
                </div>
                <div className="mt-[8px] line-clamp-2 text-[13px]">
                  {(review.posts || []).map((post) => post.providerIdentifier).join(', ') || review.id}
                </div>
              </button>
            ))}
            {!data?.data?.length && (
              <div className="rounded-[4px] border border-newBorder p-[16px] text-[13px] text-customColor18">
                No reviews in this status.
              </div>
            )}
          </div>
        </div>

        <div className="min-h-0 overflow-auto border border-newBorder bg-newBgColor p-[16px]">
          {selected ? (
            <div className="flex flex-col gap-[16px]">
              <div className="flex flex-wrap items-start justify-between gap-[12px]">
                <div>
                  <div className="text-[20px] font-semibold">Compliance Review</div>
                  <div className="mt-[4px] text-[13px] text-customColor18">{selected.id}</div>
                </div>
                <div className="rounded-[4px] border border-newBorder px-[10px] py-[6px] text-[12px]">
                  {selected.status}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-[12px] max-md:grid-cols-1">
                <div className="border border-newBorder bg-newBgColorInner p-[12px]">
                  <div className="text-[12px] uppercase text-customColor18">Publish Time</div>
                  <div className="mt-[4px] text-[14px]">
                    {new Date(selected.requestedPublishDate).toLocaleString()}
                  </div>
                </div>
                <div className="border border-newBorder bg-newBgColorInner p-[12px]">
                  <div className="text-[12px] uppercase text-customColor18">Submitter</div>
                  <div className="mt-[4px] text-[14px]">{selected.submitterUserId || 'unknown'}</div>
                </div>
              </div>

              <div className="flex flex-col gap-[10px]">
                {(selected.posts || []).map((post) => (
                  <div key={post.postId} className="border border-newBorder bg-newBgColorInner p-[12px]">
                    <div className="text-[13px] font-semibold">
                      {post.integrationName || post.providerIdentifier}
                    </div>
                    <div className="mt-[8px] whitespace-pre-wrap text-[14px]">{post.content}</div>
                  </div>
                ))}
              </div>

              {snapshot && (
                <pre className="max-h-[280px] overflow-auto border border-newBorder bg-newBgColorInner p-[12px] text-[12px]">
                  {snapshot}
                </pre>
              )}

              {selected.status === 'PENDING' && (
                <div className="flex flex-col gap-[10px] border border-newBorder bg-newBgColorInner p-[12px]">
                  <textarea
                    value={reason}
                    onChange={(event) => setReason(event.target.value)}
                    className="min-h-[90px] rounded-[4px] border border-newBorder bg-newBgColor p-[10px] text-[14px] outline-none"
                    placeholder="Decision note"
                  />
                  <div className="flex flex-wrap gap-[8px]">
                    <Button onClick={decide('approve')}>Approve</Button>
                    <Button secondary={true} onClick={decide('changes-requested')}>
                      Request Changes
                    </Button>
                    <Button secondary={true} onClick={decide('reject')}>
                      Reject
                    </Button>
                  </div>
                </div>
              )}
            </div>
          ) : (
            <div className="text-[14px] text-customColor18">Select a review.</div>
          )}
        </div>
      </div>
    </div>
  );
};
