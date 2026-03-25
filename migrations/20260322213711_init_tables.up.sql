CREATE EXTENSION IF NOT EXISTS pgcrypto;

create table users(
    user_id uuid primary key default gen_random_uuid(),
    email varchar(255) not null unique,
    password_hash text not null,
    role varchar(50) not null check (role in ('admin', 'user')),
    created_at timestamptz not null default now()
);

create table rooms(
    room_id uuid primary key default gen_random_uuid(),
    name varchar(50) not null,
    description text,
    capacity integer check (capacity > 0),
    created_at timestamptz not null default now()
);

create table schedules(
    schedule_id uuid primary key default gen_random_uuid(),
    room_id uuid not null unique,
    foreign key (room_id) references rooms(room_id),
    start_time time not null,
    end_time time not null, 
    days_of_week integer[] not null,
    created_at timestamptz not null default now(),
    check (start_time < end_time)
);


create table slots(
    slot_id uuid primary key default gen_random_uuid(),
    room_id uuid not null,
    foreign key (room_id) references rooms(room_id),
    start_time timestamptz not null,
    end_time timestamptz not null,
    created_at timestamptz not null default now(),
    check (start_time < end_time),
    check (end_time = start_time + interval '30 minutes'),
    unique (room_id, start_time)
);



create table bookings(
    booking_id uuid primary key default gen_random_uuid(),
    slot_id uuid not null,
    foreign key (slot_id) references slots(slot_id),
    user_id uuid not null,
    foreign key (user_id) references users(user_id),
    status varchar(50) not null check (status in ('active', 'cancelled')),
    conference_link text null,
    created_at timestamptz not null default now()
); 

create unique index unique_active_booking_per_slot
on bookings(slot_id)
where status = 'active';