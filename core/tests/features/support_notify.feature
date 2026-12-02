@support
Feature: The owner is emailed about support messages

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: A contact message emails the owner
    When a visitor sends the contact form with name "Minh" email "minh@example.com" phone "" and the message "Đơn của tôi chưa nhận được"
    Then the outbox holds a message to "owner@example.com" containing "Đơn của tôi chưa nhận được"

  Scenario: Two chat lines in a row send the owner only one email
    When the visitor writes "Shop có giao Hà Nội không?" in the chat
    And the visitor writes "Còn size M không?" in the chat
    Then the owner gets 1 support email to "owner@example.com"

  Scenario: A robot's contact form sends no email
    When a robot fills in the hidden field of the contact form
    Then the owner gets 0 support emails to "owner@example.com"
