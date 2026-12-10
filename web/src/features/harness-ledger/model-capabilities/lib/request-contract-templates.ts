/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
export type RequestContractKind = 'video' | 'image'

export interface RequestContractTemplate {
  id: string
  kind: RequestContractKind
  labelKey: string
  descriptionKey: string
  build: () => Record<string, unknown>
}

export const MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID = 'custom'

// These six templates mirror the contract names and fields already used by the
// seed data and the gateway's public media API. Templates only fill the JSON
// stored in request_contract; they do not add another storage shape.
export const MODEL_CAPABILITY_REQUEST_CONTRACT_TEMPLATES: RequestContractTemplate[] =
  [
    {
      id: 'openai_video_v1',
      kind: 'video',
      labelKey: 'Standard video protocol',
      descriptionKey:
        'Role-based image/video inputs with aspect ratio and whole-second duration.',
      build: () => ({
        name: 'openai_video_v1',
        endpoint: '/v1/videos',
        image_field: 'image_with_roles',
        image_roles: ['first_frame', 'last_frame', 'reference_image'],
        video_field: 'video_with_roles',
        aspect_ratio_field: 'aspect_ratio',
        seconds_field: 'seconds',
        seconds_type: 'integer',
      }),
    },
    {
      id: 'openai_video_minimax_v1',
      kind: 'video',
      labelKey: 'MiniMax video protocol',
      descriptionKey:
        'Standard video fields plus the images alias and a resolution field.',
      build: () => ({
        name: 'openai_video_minimax_v1',
        endpoint: '/v1/videos',
        image_field: 'image_with_roles',
        image_roles: ['first_frame', 'last_frame', 'reference_image'],
        image_aliases: ['images'],
        video_field: 'video_with_roles',
        resolution_field: 'resolution',
        aspect_ratio_field: 'aspect_ratio',
        seconds_field: 'seconds',
        seconds_type: 'integer',
      }),
    },
    {
      id: 'openai_video_omni_v1',
      kind: 'video',
      labelKey: 'Omni video protocol',
      descriptionKey:
        'Image inputs with the images alias, aspect ratio, and a fixed 720p size.',
      build: () => ({
        name: 'openai_video_omni_v1',
        endpoint: '/v1/videos',
        image_field: 'image_with_roles',
        image_aliases: ['images'],
        aspect_ratio_field: 'aspect_ratio',
        size_field: 'size',
        seconds_field: null,
      }),
    },
    {
      id: 'openai_video_edit_v1',
      kind: 'video',
      labelKey: 'Video edit protocol',
      descriptionKey:
        'Video edit requests with action, source URL, resolution, and audio setting.',
      build: () => ({
        name: 'openai_video_edit_v1',
        endpoint: '/v1/videos',
        action: 'video-edit',
        url_field: 'url',
        resolution_field: 'resolution',
        audio_setting_field: 'audio_setting',
        seconds_field: null,
        aspect_ratio_field: null,
      }),
    },
    {
      id: 'openai_image_v1',
      kind: 'image',
      labelKey: 'OpenAI image protocol',
      descriptionKey:
        'Image generation with prompt, size, n=1, and a base64 response.',
      build: () => ({
        name: 'openai_image_v1',
        endpoint: '/v1/images/generations',
        prompt_field: 'prompt',
        size_field: 'size',
        n_field: 'n',
        n: 1,
        response_format_field: 'response_format',
        response_format: 'b64_json',
      }),
    },
    {
      id: 'gemini_image_v1',
      kind: 'image',
      labelKey: 'Gemini image protocol',
      descriptionKey:
        'Gemini image requests with contents/parts and generationConfig image settings.',
      build: () => ({
        name: 'gemini_image_v1',
        endpoint: '/v1beta/models/{model}:generateContent',
        contents_field: 'contents',
        parts_field: 'parts',
        text_field: 'text',
        image_config_field: 'generationConfig.imageConfig',
        aspect_ratio_field: 'generationConfig.imageConfig.aspectRatio',
        image_size_field: 'generationConfig.imageConfig.imageSize',
        candidate_count: 1,
      }),
    },
  ]

export function findRequestContractTemplate(
  id: string | null | undefined
): RequestContractTemplate | undefined {
  if (!id) return undefined
  return MODEL_CAPABILITY_REQUEST_CONTRACT_TEMPLATES.find(
    (template) => template.id === id
  )
}

// Existing rows are matched by contract name, which also survives rows whose
// advanced JSON was edited outside the console.
export function matchRequestContractTemplate(
  contract: Record<string, unknown> | null | undefined,
  kind: string
): RequestContractTemplate | undefined {
  const name = contract?.name
  if (typeof name !== 'string') return undefined
  return MODEL_CAPABILITY_REQUEST_CONTRACT_TEMPLATES.find(
    (template) => template.kind === kind && template.id === name
  )
}

// New rows get their contract from the supplier's model family. Existing rows
// never pass through here: their stored contract is sent back untouched. An
// image model outside the known families stays empty instead of guessing.
export function matchNewRequestContract(
  modelName: string,
  kind: string
): RequestContractTemplate | undefined {
  const name = modelName.trim().toLowerCase()
  if (name.startsWith('nano banana')) {
    return findRequestContractTemplate('gemini_image_v1')
  }
  if (name.startsWith('gpt-image')) {
    return findRequestContractTemplate('openai_image_v1')
  }
  if (name.startsWith('minimax-h3')) {
    return findRequestContractTemplate('openai_video_minimax_v1')
  }
  if (name.startsWith('gemini-omni')) {
    return findRequestContractTemplate('openai_video_omni_v1')
  }
  if (name.endsWith('-edit-second')) {
    return findRequestContractTemplate('openai_video_edit_v1')
  }
  if (kind === 'video') {
    return findRequestContractTemplate('openai_video_v1')
  }
  return undefined
}
