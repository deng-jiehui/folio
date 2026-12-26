export interface User {
  id: number
  nickname: string
  avatar: string
  bio: string
}
export type Visibility = 'public' | 'private'
export interface Card {
  id: string
  author: User
  title: string
  description: string
  tags: string[]
  cover_url: string
  published_at: string | null
  visibility?: Visibility
  likes?: number
  favs?: number
  liked?: boolean
  faved?: boolean
  highlight?: {title?:string, body?:string}
}
export interface Detail extends Card {
  status: 'draft' | 'published'
  edit_version: number
  revision: number
  hidden?: boolean
  content_url: string
}
export interface Block {
  anchor: string
  kind: 'text' | 'heading' | 'code'
  text: string
  heading: string
}
export interface PassagePage { revision:number, blocks:Block[], title:string }
export interface Page<T> {items:T[], next_cursor:string}
export interface Comment {
  id:number
  parent_id:number
  author_id:number
  nickname:string
  body:string
  created_at:string
}
export interface Report {
  id:number
  post_id:string
  title:string
  comment_id:number
  hidden:boolean
  reason:string
  created_at:string
}
export interface Draft {
  id:string
  title:string
  description:string
  updated_at:string
  published_at:string|null
}
export interface Trashed {
  id:string
  title:string
  expires_at:string
  edit_version:number
}
export type Upload = {upload_url:string, object_key:string, image_url:string}
